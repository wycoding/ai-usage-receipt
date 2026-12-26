package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

//go:embed rates/pricing-*.json
var tables embed.FS

// Local usage adapters only. No cloud sync, quota lookup, model prompts, or leaderboard.
const clients = "codex,claude,opencode,gemini,workbuddy,codebuddy,zcode,dsh,kimi,qwen,pi,hermes,openclaw,cline,roocode,kilocode,kilo,goose,copilot,droid,mcode,kiro,crush,reasonix,zed,qoder,omp"

type entry struct {
	Agent   string   `json:"agent"`
	Model   string   `json:"model"`
	Date    string   `json:"date"`
	Input   int64    `json:"input"`
	Read    int64    `json:"read"`
	Write   int64    `json:"write"`
	Output  int64    `json:"output"`
	Partial bool     `json:"partial,omitempty"`
	USD     *float64 `json:"usd"`
	Source  string   `json:"source"`
}

type snapshot struct {
	Generated string           `json:"generated"`
	Zone      string           `json:"zone"`
	Rows      []entry          `json:"rows"`
	Nights    map[string]int64 `json:"nights"`
	Warnings  []string         `json:"warnings"`
}

type contribution struct {
	Date    string
	Totals  struct{ Tokens int64 }
	Clients []struct {
		Client, ModelID string
		Tokens          struct{ Input, CacheRead, CacheWrite, Output, Reasoning int64 }
		Cost            float64
		CostProvenance  struct{ Kind string }
	}
}

var safeID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_./:+-]{0,110}$`)
var sensitive = regexp.MustCompile(`(?i)(?:^|/)(?:sk[-_]|ghp_|eyJ|bearer|api[_-]?key|token[-_])|[a-zA-Z0-9]{40,}`)

func label(value, fallback string) string {
	if !safeID.MatchString(value) || sensitive.MatchString(value) {
		return fallback
	}
	return value
}

// Tokscale can use fuzzy aliases (even "-free" variants). Only accept prices
// where our public snapshot also contains the exact model ID.
func catalogKeys() map[string]bool {
	keys := map[string]bool{}
	files, _ := tables.ReadDir("rates")
	for _, file := range files {
		raw, _ := tables.ReadFile("rates/" + file.Name())
		var catalog struct{ Data map[string]json.RawMessage }
		if json.Unmarshal(raw, &catalog) != nil {
			continue
		}
		for model := range catalog.Data {
			id := strings.ToLower(model)
			keys[id] = true
			keys[id[strings.LastIndex(id, "/")+1:]] = true
		}
	}
	return keys
}

func normalize(raw []byte) (*snapshot, error) {
	keys := catalogKeys()
	var graph struct {
		Meta          struct{ Version string }
		Summary       struct{ TotalTokens int64 }
		Contributions []contribution
	}
	if json.Unmarshal(raw, &graph) != nil || graph.Contributions == nil || graph.Meta.Version != "4.26.1" {
		return nil, errors.New("统计引擎返回的数据格式不兼容，请使用随包提供的 Tokscale 4.26.1。")
	}
	data := &snapshot{Rows: []entry{}, Warnings: []string{}}
	var total int64

	for _, day := range graph.Contributions {
		if _, err := time.Parse(time.DateOnly, day.Date); err != nil {
			return nil, errors.New("遇到无效的日期。")
		}
		var sum int64
		for _, r := range day.Clients {
			t := r.Tokens
			for _, n := range []int64{t.Input, t.CacheRead, t.CacheWrite, t.Output, t.Reasoning} {
				if n < 0 || n > 1<<53-1 {
					return nil, errors.New("用量超出可核算范围。")
				}
				sum += n
			}
			if t.Input+t.CacheRead+t.CacheWrite+t.Output+t.Reasoning == 0 {
				continue
			}
			// In graph 4.26.1 reasoning is separate from output. Verify against the source totals below.
			e := entry{Agent: label(r.Client, "未知客户端"), Model: label(r.ModelID, "未知模型"), Date: day.Date,
				Input: t.Input, Read: t.CacheRead, Write: t.CacheWrite, Output: t.Output + t.Reasoning, Source: "Tokscale"}
			kind := strings.ToLower(r.CostProvenance.Kind)
			if keys[strings.ToLower(e.Model)] && r.Cost > 0 && kind != "unknown" && kind != "unpriced" && !math.IsInf(r.Cost, 0) {
				e.USD = &r.Cost
				if kind == "partial" || kind == "mixed" {
					e.Partial = true
				}
			}
			data.Rows = append(data.Rows, e)
		}
		if sum != day.Totals.Tokens {
			return nil, errors.New("每日 Token 分项不平衡，已停止生成以避免重复计量。")
		}
		total += sum
	}
	if total != graph.Summary.TotalTokens || total > 1<<53-1 {
		return nil, errors.New("总量与每日明细不符，已停止生成。")
	}
	return data, nil
}

func nightCounts(raw []byte) map[string]int64 {
	var hourly struct {
		Entries []struct {
			Hour         string
			MessageCount int64
		}
	}
	if json.Unmarshal(raw, &hourly) != nil || len(hourly.Entries) == 0 {
		return nil
	}
	nights := make(map[string]int64)
	for _, e := range hourly.Entries {
		h, err := time.Parse("2006-01-02 15:04", e.Hour)
		if err != nil || e.MessageCount < 0 {
			return nil
		}
		if h.Hour() < 5 {
			nights[h.Format(time.DateOnly)] += e.MessageCount
		}
	}
	return nights
}

func engine() string {
	exe, _ := os.Executable()
	name := "tokscale"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(filepath.Dir(exe), name)
}

func invoke(ctx context.Context, bin, cache, home, report, selected string) ([]byte, string, error) {
	args := []string{report, "--offline", "--no-spinner", "--client", selected}
	if report == "hourly" {
		args = append(args, "--json")
	}
	if home != "" {
		args = append(args, "--home", home)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "TOKSCALE_CONFIG_DIR="+cache, "RAYON_NUM_THREADS=4")
	quiet(cmd)
	var diag bytes.Buffer
	cmd.Stderr = &diag
	raw, err := cmd.Output()
	return raw, diag.String(), err
}

func scan(ctx context.Context, bin, home string) (*snapshot, error) {
	dir, err := os.MkdirTemp("", "ai-receipt-")
	if err != nil {
		return nil, errors.New("无法建立本机临时目录。")
	}
	defer os.RemoveAll(dir)
	if err := prepareRates(dir); err != nil {
		return nil, err
	}
	data, err := graph(ctx, bin, dir, home, clients)
	if err != nil {
		return nil, err
	}
	stamp(data, time.Now())
	if len(data.Rows) > 0 {
		data.Nights, err = hourly(ctx, bin, dir, home, clients)
	}
	return data, err
}

func prepareRates(dir string) error {
	cache := filepath.Join(dir, "cache")
	if os.MkdirAll(cache, 0700) != nil {
		return errors.New("无法准备离线价目表。")
	}
	files, _ := tables.ReadDir("rates")
	for _, file := range files {
		contents, err := tables.ReadFile("rates/" + file.Name())
		if err != nil || os.WriteFile(filepath.Join(cache, file.Name()), contents, 0600) != nil {
			return errors.New("无法加载离线价目表。")
		}
	}
	return nil
}

func graph(ctx context.Context, bin, dir, home, selected string) (*snapshot, error) {
	raw, diag, err := invoke(ctx, bin, dir, home, "graph", selected)
	if ctx.Err() != nil {
		return nil, errors.New("扫描超时或已取消，请重新打开小票。")
	}
	if err != nil {
		return nil, errors.New("无法运行统计引擎。请完整解压应用，保留原始目录结构，并检查本机访问权限。")
	}
	data, err := normalize(raw)
	if err != nil {
		return nil, err
	}
	if match := regexp.MustCompile(`(\d+) of (\d+) inspected rollout files`).FindStringSubmatch(diag); len(match) > 0 {
		count, _ := strconv.Atoi(match[1])
		data.Warnings = append(data.Warnings, fmt.Sprintf("有 %d 份 Codex 日志没有可用计数，未纳入统计。", count))
	}
	return data, nil
}

func stamp(data *snapshot, now time.Time) {
	data.Generated = now.Format("2006-01-02 15:04")
	data.Zone = now.Location().String()
	if data.Zone == "Local" || data.Zone == "" {
		data.Zone = now.Format("UTC-07:00")
	}
}

func hourly(ctx context.Context, bin, dir, home, selected string) (map[string]int64, error) {
	// Hourly only supplies night message counts. Never add its usage to graph.
	raw, _, err := invoke(ctx, bin, dir, home, "hourly", selected)
	nights := nightCounts(raw)
	if err != nil || nights == nil {
		return nil, errors.New("无法核对分时统计，请稍后重试。")
	}
	return nights, nil
}
