package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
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

func refresh(ctx context.Context, bin, home string) (*snapshot, error) {
	result, err := scan(ctx, bin, home)
	if err == nil && ctx.Err() == nil {
		if remember(cachePath(bin, home), result) != nil {
			result.Warnings = append(result.Warnings, "本次统计已完成，但无法保存本机缓存。")
		}
	}
	return result, err
}
