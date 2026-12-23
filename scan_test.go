package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstantPreview(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LocalAppData", dir)
	root, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, "AI-Usage-Receipt")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "usage-v1.json")
	sample := `{"generated":"2026-12-19 21:50","zone":"Asia/Shanghai","rows":[{"agent":"codex","model":"test-model","date":"2026-12-19","input":347113,"output":80,"source":"Tokscale"}],"warnings":[],"private":"NEVER_EMBED"}`
	read := func(home string) string {
		w := httptest.NewRecorder()
		appHandler("localhost", "/test/", engine(), home).ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/test/", nil))
		return w.Body.String()
	}
	if err := os.WriteFile(file, []byte(sample), 0600); err != nil {
		t.Fatal(err)
	}
	html := read("")
	if !strings.Contains(html, "347113") || strings.Contains(html, "NEVER_EMBED") {
		t.Fatal("expected a sanitized previous report on first paint")
	}
	if strings.Contains(read(dir), "347113") || strings.Contains(page(nil), "347113") {
		t.Fatal("unexpected shared data in isolated page")
	}
	if err := os.WriteFile(file, []byte(sample[:len(sample)-3]), 0600); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(""), "347113") {
		t.Fatal("corrupt cache must be ignored")
	}
}

func TestPreserveLastBill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "usage.json")
	bill := &snapshot{Generated: "2026-12-21 09:15", Zone: "Asia/Shanghai", Rows: []entry{
		{Agent: "codex", Model: "model", Source: "Tokscale", Date: "2026-12-21", Output: 123},
	}}
	if err := remember(path, bill); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []*snapshot{nil, {}, {Generated: bill.Generated, Rows: bill.Rows, Zone: bill.Zone, Nights: map[string]int64{"x": -1}}} {
		if err := remember(path, bad); err != nil {
			t.Fatal(err)
		}
		if got := previousReport(path); got == nil || got.Rows[0].Output != 123 {
			t.Fatal("empty or invalid results overwrote the last valid report")
		}
	}
	bill.Rows[0].Output = 234
	if err := remember(path, bill); err != nil {
		t.Fatal(err)
	}
	if got := previousReport(path); got == nil || got.Rows[0].Output != 234 {
		t.Fatal("new result not visible")
	}
}

const fixture = `{"meta":{"version":"4.26.1"},"summary":{"totalTokens":120},
"contributions":[{"date":"2026-11-23","totals":{"tokens":120},"clients":[
 {"client":"codex","modelId":"gpt-6.3-astra","tokens":{"input":5,"cacheRead":80,"cacheWrite":5,"output":8,"reasoning":2},"cost":1.52,"costProvenance":{"kind":"estimated"},"message":"SENSITIVE-MARKER"},
 {"client":"workbuddy","modelId":"hy4-flash-free","tokens":{"output":11},"cost":1.45,"costProvenance":{"kind":"estimated"}},
 {"client":"claude","modelId":"sk-SENSITIVE-MARKER","tokens":{"input":9},"cost":0}
]}]}`

func TestNormalize(t *testing.T) {
	report, err := normalize([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Rows) != 3 || report.Rows[0].Output != 10 || *report.Rows[0].USD != 1.52 {
		t.Fatal("token split or price mismatch")
	}
	if report.Rows[1].USD != nil || report.Rows[2].USD != nil {
		t.Fatal("unknown price must not enter cost")
	}
	raw, _ := json.Marshal(report)
	if strings.Contains(string(raw), "SENSITIVE-MARKER") {
		t.Fatal("unexpected text passed to browser")
	}
}

func TestRejectInvalidTotals(t *testing.T) {
	for _, s := range []string{strings.Replace(fixture, "120", "200", 1), strings.Replace(fixture, "80", "88", 1), strings.Replace(fixture, "4.26.1", "0.0.1", 1)} {
		if _, err := normalize([]byte(s)); err == nil {
			t.Fatal("expected invalid input to be rejected")
		}
	}
}

func TestHourly(t *testing.T) {
	counts := nightCounts([]byte(`{"entries":[
  {"hour":"2026-12-01 00:00","messageCount":4},{"hour":"2026-12-01 04:00","messageCount":8},
  {"hour":"2026-12-01 05:00","messageCount":10},{"hour":"2026-11-30 23:00","messageCount":6}
 ]}`))
	if len(counts) != 1 || counts["2026-12-01"] != 12 || nightCounts(nil) != nil {
		t.Fatal("night window")
	}
}

func TestPreviewGuard(t *testing.T) {
	host := "127.0.0.1:8832"
	h := appHandler(host, "/example/", "unused", "")
	for _, test := range []struct {
		url, method string
		code        int
	}{
		{"http://" + host + "/example/", "GET", 200},
		{"http://" + host + "/example/", "POST", 403},
		{"http://evil.test/example/", "GET", 404},
		{"http://" + host + "/", "GET", 404},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(test.method, test.url, nil))
		if w.Code != test.code {
			t.Fatal("unexpected host or origin acceptance")
		}
	}
}

func TestPartialCost(t *testing.T) {
	for _, kind := range []string{"partial", "mixed", "estimated"} {
		report, err := normalize([]byte(strings.ReplaceAll(fixture, "estimated", kind)))
		if err != nil {
			t.Fatal(err)
		}
		r := report.Rows[0]
		if r.Partial != (kind != "estimated") || r.USD == nil || *r.USD != 1.52 || report.Rows[1].Partial {
			t.Fatalf("incorrect coverage for %s", kind)
		}
	}
}

func TestPartialCache(t *testing.T) {
	r, err := normalize([]byte(strings.ReplaceAll(fixture, "estimated", "mixed")))
	if err != nil {
		t.Fatal(err)
	}
	r.Zone = "UTC"
	r.Generated = "2026-12-23 12:00"
	path := filepath.Join(t.TempDir(), "bill.json")
	if err := remember(path, r); err != nil {
		t.Fatal(err)
	}
	got := previousReport(path)
	if got == nil || !got.Rows[0].Partial {
		t.Fatal("pricing coverage lost on reload")
	}
	got.Rows[0].Partial = false
	got.Warnings = []string{"有部分记录缺少完整定价，金额仅含可估价的部分。"}
	if validReport(got) {
		t.Fatal("incomplete legacy snapshot should be rescanned")
	}
}
