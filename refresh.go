package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const calibration = 24 * time.Hour

// Tokscale transfers some rollouts to OpenClaw and drops mirrored turns
// only when both lanes run together. Keep this as a single replacement unit.
func group(id string) string {
	if id == "codex" || id == "openclaw" {
		return "codex,openclaw"
	}
	if strings.HasPrefix(id, "cc-mirror/") {
		return "claude"
	}
	return id
}

func groups() []string {
	var result []string
	for _, id := range strings.Split(clients, ",") {
		if id != "openclaw" {
			result = append(result, group(id))
		}
	}
	return result
}

type scanner struct {
	bin, root, home string
	now             func() time.Time
	sources         func(context.Context) (stamps, error)
}

func (a scanner) version(now time.Time) string {
	hash := sha256.New()
	fmt.Fprintf(hash, "v2 4.26.1 %s %s %s %s", clients, now.Location(), now.Format("MST -0700"), os.Getenv("TZ"))
	if info, err := os.Stat(a.bin); err == nil {
		fmt.Fprint(hash, info.Size(), info.ModTime().UnixNano())
	}
	files, _ := tables.ReadDir("rates")
	for _, file := range files {
		data, _ := tables.ReadFile("rates/" + file.Name())
		fmt.Fprintf(hash, "%s %x", file.Name(), sha256.Sum256(data))
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func refresh(ctx context.Context, bin, home, action string) (*snapshot, error) {
	path := cachePath(bin, home)
	if path == "" {
		if action == "clear" {
			return nil, errors.New("当前为独立扫描，未使用本机缓存。")
		}
		return scan(ctx, bin, home)
	}
	user, err := os.UserHomeDir()
	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		user, err = home, nil
	}
	if err != nil {
		return nil, errors.New("无法确定当前用户目录。")
	}
	a := scanner{bin: bin, root: filepath.Dir(path), now: localNow, sources: func(ctx context.Context) (stamps, error) {
		return inventory(ctx, user, os.Getenv)
	}}
	return a.run(ctx, action)
}

var errCache = errors.New("无法更新本机缓存，请检查磁盘空间和访问权限。")
var errSources = errors.New("无法检查本地用量记录，请检查读取权限后重试。")

func (a scanner) run(ctx context.Context, action string) (*snapshot, error) {
	lock, err := lockCache(a.root)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if action == "clear" {
		return &snapshot{}, clearCache(a.root)
	}

	dir := filepath.Join(a.root, "parser")
	now := a.now()
	version := a.version(now)
	s := loadState(a.root)
	var prior *snapshot
	if s != nil {
		prior = s.report()
	} else {
		prior = previousReport(filepath.Join(a.root, "usage-v1.json"))
	}
	before, err := a.sources(ctx)
	if err != nil {
		return nil, errSources
	}
	rebuild := s == nil || s.Version != version || s.Calibrated > now.Unix() || now.Sub(time.Unix(s.Calibrated, 0)) >= calibration
	if !rebuild && action == "poll" && maps.Equal(before, s.Sources) && strings.HasPrefix(s.Generated, now.Format(time.DateOnly)) {
		// A quiet in-window poll only needs metadata. Check shard integrity
		// on each launch and before any use by the engine.
		return prior, nil
	}
	if !rebuild {
		digest, err := parserDigest(dir, false)
		rebuild = err != nil || s.Parser != digest
	}
	if rebuild {
		if os.RemoveAll(dir) != nil || privateDir(dir) != nil || prepareRates(dir) != nil {
			return nil, errCache
		}
		s = &state{Parts: map[string]*snapshot{}, Version: version, Calibrated: now.Unix()}
	}
	force := action == "scan" || rebuild
	// Changes between graph and hourly must not become the clean baseline.
	// Retry just the racing groups against the freshly warmed parser.
	for attempt := 0; attempt < 3; attempt++ {
		changed := changedGroups(s.Sources, before)
		if !force && len(changed) == 0 && s.Generated != "" && strings.HasPrefix(s.Generated, now.Format(time.DateOnly)) {
			return s.report(), nil
		}
		if err := a.replace(ctx, dir, s, changed, force); err != nil {
			return nil, err
		}
		s.Sources = before
		after, err := a.sources(ctx)
		if err != nil {
			return nil, errSources
		}
		if !maps.Equal(before, after) {
			before = after
			force = false
			continue
		}
		if ctx.Err() != nil {
			return nil, errors.New("扫描超时或已取消。")
		}
		report := s.report()
		stamp(report, a.now())
		if len(report.Rows) == 0 && prior != nil && len(prior.Rows) > 0 {
			// A transient empty read must not erase the last good bill. Accept an
			// empty replacement when the previously counted sources are gone.
			for _, row := range prior.Rows {
				for _, id := range strings.Split(group(row.Agent), ",") {
					if before[id] != emptyDigest {
						return nil, errors.New("未读到有效用量，请检查源文件或稍后重试。")
					}
				}
			}
		}
		if len(report.Rows) > 0 && !validReport(report) {
			return nil, errors.New("合并结果无效，已停止更新。")
		}
		s.Generated, s.Zone = report.Generated, report.Zone
		s.Parser, err = parserDigest(dir, true)
		if err != nil || s.save(a.root) != nil {
			return nil, errCache
		}
		_ = os.Remove(filepath.Join(a.root, "usage-v1.json"))
		return report, nil
	}
	return nil, errors.New("日志仍在写入，将稍后重试。")
}

func changedGroups(old, current stamps) map[string]bool {
	changed := map[string]bool{}
	for _, id := range strings.Split(clients, ",") {
		if old[id] != current[id] {
			changed[group(id)] = true
		}
	}
	// OpenCode can newly claim or release a Claude SDK transcript. Claude-only
	// scans already perform the lookup, so this dependency is one-way.
	if old["opencode-db"] != current["opencode-db"] && current["claude"] != emptyDigest {
		changed["claude"] = true
	}
	return changed
}

func (a scanner) replace(ctx context.Context, dir string, s *state, changed map[string]bool, force bool) error {
	var selected []string
	for _, id := range groups() {
		if force || changed[id] {
			selected = append(selected, id)
		}
	}
	if len(selected) == 0 {
		return nil
	}
	// A warm Claude shard retains compacted history even after a rewrite.
	// A changed SQLite store may have deleted rows below its high-water mark.
	// Rebuild these namespaces only. Other parsers check their file fingerprints.
	cache := filepath.Join(dir, "cache")
	for _, id := range []string{"claude", "opencode"} {
		if changed[id] {
			if os.RemoveAll(filepath.Join(cache, "source-message-cache-v2", id)) != nil {
				return errCache
			}
		}
	}
	if changed["opencode"] {
		for _, name := range []string{"opencode-claude-agent-claims", "opencode-migration.json"} {
			if os.RemoveAll(filepath.Join(cache, name)) != nil {
				return errCache
			}
		}
	}
	filter := strings.Join(selected, ",")
	if force {
		filter = clients
	}
	result, err := graph(ctx, a.bin, dir, a.home, filter)
	if err != nil {
		return err
	}
	parts := map[string]*snapshot{}
	for _, id := range selected {
		parts[id] = &snapshot{}
	}
	for _, row := range result.Rows {
		part := parts[group(row.Agent)]
		if part == nil {
			return errors.New("统计引擎返回了范围外的工具，请检查引擎版本。")
		}
		part.Rows = append(part.Rows, row)
	}
	if part := parts[group("codex")]; part != nil {
		part.Warnings = result.Warnings
	}
	for _, id := range selected {
		part := parts[id]
		// Hourly aggregates clients into the same time bin, without their
		// individual counts. Query each active group so it can be replaced later.
		if len(part.Rows) > 0 {
			part.Nights, err = hourly(ctx, a.bin, dir, a.home, id)
			if err != nil {
				return err
			}
		}
		s.Parts[id] = part
	}
	return nil
}
