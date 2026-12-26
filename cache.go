package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Only the default local scan may share a previous report. In particular a
// fixture --home or a different engine must never see or replace real data.
func cachePath(bin, home string) string {
	if home != "" || bin != engine() {
		return ""
	}
	root, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "AI-Usage-Receipt", "usage-v1.json")
}

func validReport(s *snapshot) bool {
	if s == nil || len(s.Rows) == 0 || s.Zone == "" {
		return false
	}
	if _, err := time.Parse("2006-01-02 15:04", s.Generated); err != nil {
		return false
	}
	// Older snapshots recorded incomplete prices only as a global warning.
	for _, w := range s.Warnings {
		if w == "有部分记录缺少完整定价，金额仅含可估价的部分。" {
			return false
		}
	}
	var total int64
	for _, r := range s.Rows {
		if _, err := time.Parse(time.DateOnly, r.Date); err != nil || r.Date > s.Generated[:10] || r.Source != "Tokscale" || r.Agent == "" || r.Model == "" || (r.USD != nil && *r.USD < 0 || r.Partial && (r.USD == nil || *r.USD <= 0)) {
			return false
		}
		for _, n := range []int64{r.Input, r.Read, r.Write, r.Output} {
			if n < 0 || n > (1<<53)-1-total {
				return false
			}
			total += n
		}
	}
	for _, n := range s.Nights {
		if n < 0 || n > 1<<53-1 {
			return false
		}
	}
	return total > 0
}

func previousReport(path string) *snapshot {
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	const limit = 16 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	var report snapshot
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &report) != nil || !validReport(&report) {
		return nil
	}
	return &report
}

func remember(path string, s *snapshot) error {
	if path == "" || !validReport(s) {
		return nil
	}
	return writeJSON(path, s)
}

func writeJSON(path string, s any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".usage-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(s)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

const stateName = "usage-v2.json"

type state struct {
	Version         string
	Calibrated      int64
	Sources         stamps
	Parser          string
	Generated, Zone string
	Parts           map[string]*snapshot
}

func (s *state) report() *snapshot {
	out := &snapshot{Generated: s.Generated, Zone: s.Zone, Rows: []entry{}, Warnings: []string{}, Nights: map[string]int64{}}
	for _, id := range groups() {
		part := s.Parts[id]
		if part == nil {
			continue
		}
		out.Rows = append(out.Rows, part.Rows...)
		out.Warnings = append(out.Warnings, part.Warnings...)
		for day, n := range part.Nights {
			out.Nights[day] += n
		}
	}
	return out
}

type envelope struct {
	Data     json.RawMessage
	Checksum string
}

func (s *state) save(root string) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return writeJSON(filepath.Join(root, stateName), envelope{raw, fmt.Sprintf("%x", sha256.Sum256(raw))})
}

func loadState(root string) *state {
	f, err := os.Open(filepath.Join(root, stateName))
	if err != nil {
		return nil
	}
	defer f.Close()
	var e envelope
	var s state
	data, err := io.ReadAll(io.LimitReader(f, 32<<20))
	if err != nil || json.Unmarshal(data, &e) != nil || fmt.Sprintf("%x", sha256.Sum256(e.Data)) != e.Checksum ||
		json.Unmarshal(e.Data, &s) != nil || s.Parts == nil || s.Sources == nil {
		return nil
	}
	if report := s.report(); len(report.Rows) > 0 && !validReport(report) {
		return nil
	}
	return &s
}

func lastBill(bin, home string) *snapshot {
	path := cachePath(bin, home)
	if path == "" {
		return nil
	}
	if s := loadState(filepath.Dir(path)); s != nil {
		return s.report()
	}
	return previousReport(path)
}

func privateDir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return errors.New("无效缓存目录")
	}
	return os.Chmod(path, 0700)
}

// The lock file stays in place. Closing its handle releases the OS lock,
// including after a crash. Never remove the WebView profile or sibling caches.
func lockCache(root string) (*os.File, error) {
	if privateDir(root) != nil {
		return nil, errors.New("无法建立本机私有缓存目录。")
	}
	f, err := os.OpenFile(filepath.Join(root, "refresh.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, errors.New("无法访问本机缓存。")
	}
	if lockExclusive(f) != nil {
		f.Close()
		return nil, errors.New("另一个窗口正在更新，请稍后再试。")
	}
	return f, nil
}

func clearCache(root string) error {
	temp := regexp.MustCompile(`^\.usage-[0-9]+$`)
	failed := errors.New("未能清除全部缓存，请稍后重试。")
	if os.RemoveAll(filepath.Join(root, "parser")) != nil {
		return failed
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return failed
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == stateName || name == "usage-v1.json" || temp.MatchString(name) {
			if entry.IsDir() || os.Remove(filepath.Join(root, name)) != nil {
				return failed
			}
		}
	}
	return nil
}

// Cover pricing copies, claim/migration sidecars and binary shards. A
// successful report never depends on an unchecked, partly written cache.
func parserDigest(dir string, seal bool) (string, error) {
	hash := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("缓存中存在链接")
		}
		if d.IsDir() {
			if seal {
				return os.Chmod(path, 0700)
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return errors.New("缓存文件异常")
		}
		if seal {
			if err := os.Chmod(path, 0600); err != nil {
				return err
			}
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		sum := sha256.New()
		if _, err := io.Copy(sum, f); err != nil {
			return err
		}
		fmt.Fprintf(hash, "%q %x\n", path, sum.Sum(nil))
		return nil
	})
	return fmt.Sprintf("%x", hash.Sum(nil)), err
}
