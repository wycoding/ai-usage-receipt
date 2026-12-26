package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A subprocess double exercises the same flags, cache directory and failure
// paths on CI without downloading the engine. scripts/verify_refresh.py runs
// the packaged CLI against real JSONL/SQLite formats.
func TestMain(m *testing.M) {
	if len(os.Args) > 5 && (os.Args[1] == "hourly" || os.Args[1] == "graph") && os.Getenv("RECEIPT_DOUBLE") != "" {
		dir := os.Getenv("TOKSCALE_CONFIG_DIR")
		if _, err := os.Stat(filepath.Join(dir, "cache", "pricing-litellm.json")); err != nil {
			os.Exit(3)
		}
		f, err := os.OpenFile(os.Getenv("RECEIPT_DOUBLE"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			os.Exit(4)
		}
		fmt.Fprintln(f, os.Args[1], os.Args[5])
		f.Close()
		if os.Getenv("RECEIPT_FAIL") == os.Args[1] {
			os.Exit(2)
		}
		if os.Args[1] == "hourly" {
			fmt.Print(`{"entries":[{"hour":"2026-01-31 01:00","messageCount":2}]}`)
		} else {
			fmt.Printf(`{"meta":{"version":"4.26.1"},"summary":{"totalTokens":%s},"contributions":[{"date":"2026-01-31","totals":{"tokens":%s},"clients":[{"client":"claude","modelId":"local","tokens":{"input":%s}}]}]}`, os.Getenv("RECEIPT_COUNT"), os.Getenv("RECEIPT_COUNT"), os.Getenv("RECEIPT_COUNT"))
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestInventory(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"TOKSCALE_EXTRA_DIRS": "pi:" + filepath.Join(home, "pi-extra")}
	read := func() stamps {
		got, err := inventory(context.Background(), home, func(k string) string { return env[k] })
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	before := read()
	for _, id := range strings.Split(clients, ",") {
		if before[id] != emptyDigest {
			t.Fatal(id)
		}
	}
	files := map[string]string{
		"codex": ".codex/archived_sessions/a.jsonl.zst", "openclaw": ".moltbot/agents/a.db-wal",
		"claude": ".claude/transcripts/mock.jsonl", "opencode": ".local/share/opencode/opencode-test.db",
		"workbuddy": ".workbuddy-ai/workbuddy.db-journal", "gemini": ".gemini/tmp/session.json",
		"codebuddy": ".codebuddy/projects/sub/a.jsonl", "zcode": ".zcode/cli/db/db.sqlite-shm",
		"dsh": ".dsh/sessions/session.v2.jsonl.zstd", "kimi": ".kimi-code/sessions/wire.jsonl",
		"qwen": ".qwen/projects/a.jsonl", "pi": "pi-extra/session.jsonl", "hermes": ".hermes/profiles/mock/state.db-wal",
		"cline": ".cline/data/sessions/a.messages.json", "roocode": ".vscode-server/data/User/globalStorage/rooveterinaryinc.roo-cline/tasks/a/ui_messages.json",
		"kilocode": ".config/Code/User/globalStorage/kilocode.kilo-code/tasks/a/ui_messages.json",
		"kilo":     ".local/share/kilo/kilo.db-wal", "goose": ".local/share/goose/sessions/sessions.db",
		"copilot": ".config/Code/User/workspaceStorage/id/chatSessions/a.jsonl", "droid": ".factory/sessions/a.settings.json",
		"mcode": ".config/tokscale/headless/mcode/sample.jsonl", "kiro": ".kiro/sessions/foo/messages.jsonl",
		"crush": ".local/share/crush/projects.json", "reasonix": ".reasonix/stats/a.jsonl", "zed": ".local/share/zed/threads/threads.db",
		"qoder": ".config/com.qoder.demo/sessionMigration.sqlite-wal", "omp": ".omp/agent/sessions/a.jsonl",
	}
	for _, path := range files {
		put(t, filepath.Join(home, path), "mock")
	}
	after := read()
	for _, id := range strings.Split(clients, ",") {
		if after[id] == before[id] {
			t.Fatal("missed", id)
		}
	}
	if !maps.Equal(after, read()) {
		t.Fatal("inventory not stable")
	}
	put(t, filepath.Join(home, files["crush"]), `{"projects":[{"path":"`+filepath.ToSlash(home)+`","data_dir":"mock"}]}`)
	after = read()
	put(t, filepath.Join(home, "mock/crush.db-wal"), "transaction")
	changed := changedGroups(after, read())
	if len(changed) != 1 || !changed["crush"] {
		t.Fatal(changed)
	}
}

func TestRefreshCycle(t *testing.T) {
	home := t.TempDir()
	calls := filepath.Join(home, "calls")
	t.Setenv("RECEIPT_DOUBLE", calls)
	t.Setenv("RECEIPT_COUNT", "10")
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 31, 23, 59, 0, 0, time.FixedZone("Example", 8*3600))
	source := "first"
	a := scanner{root: filepath.Join(home, "cache"), bin: bin, home: home, now: func() time.Time { return now }, sources: func(context.Context) (stamps, error) { return stamps{"claude": source}, nil }}
	run := func(action, want string, n int64) {
		t.Helper()
		put(t, calls, "")
		got, err := a.run(context.Background(), action)
		if err != nil {
			t.Fatal(err)
		}
		trace, _ := os.ReadFile(calls)
		if want != "" {
			want = "graph " + want + "\nhourly claude\n"
		}
		if string(trace) != want {
			t.Fatalf("unexpected trace %q, expected %q", trace, want)
		}
		if len(got.Rows) != 1 || got.Rows[0].Input != n || got.Nights["2026-01-31"] != 2 || got.Generated[:10] != now.Format(time.DateOnly) {
			t.Fatal(got)
		}
	}
	run("check", clients, 10)
	run("check", "", 10)
	run("poll", "", 10)
	t.Setenv("RECEIPT_COUNT", "0")
	if _, err := a.run(context.Background(), "scan"); err == nil || loadState(a.root).report().Rows[0].Input != 10 {
		t.Fatal("unexpected empty result replaced a good bill")
	}
	t.Setenv("RECEIPT_COUNT", "10")
	now = now.Add(2 * time.Minute)
	run("check", "", 10) // Civil month rolls without reading transcripts.
	run("scan", clients, 10)
	source = "second"
	t.Setenv("RECEIPT_COUNT", "20")
	for _, mode := range []string{"graph", "hourly"} {
		t.Setenv("RECEIPT_FAIL", mode)
		if _, err := a.run(context.Background(), "check"); err == nil {
			t.Fatal("expected failure")
		}
		if got := loadState(a.root); got == nil || got.report().Rows[0].Input != 10 || got.Sources["claude"] != "first" {
			t.Fatal("failure advanced the baseline")
		}
	}
	t.Setenv("RECEIPT_FAIL", "")
	run("check", "claude", 20)
	run("check", "", 20)
	t.Setenv("RECEIPT_COUNT", "30") // Unobserved edit, identical file stamps.
	now = now.Add(calibration)
	run("check", clients, 30)
	now = now.In(time.FixedZone("Other", 9*3600))
	run("check", clients, 30)
	old := loadState(a.root)
	old.Version = "incompatible"
	if err := old.save(a.root); err != nil {
		t.Fatal(err)
	}
	run("check", clients, 30)
	put(t, filepath.Join(a.root, "parser/cache/pricing-litellm.json"), "damaged")
	run("check", clients, 30)
	if err := os.RemoveAll(filepath.Join(a.root, "parser")); err != nil {
		t.Fatal(err)
	}
	run("check", clients, 30)
	// A second edit while a scan is in flight must be retried before commit.
	read := 0
	a.sources = func(context.Context) (stamps, error) {
		read++
		if read == 1 {
			return stamps{"claude": "race"}, nil
		}
		t.Setenv("RECEIPT_COUNT", "40")
		return stamps{"claude": "latest"}, nil
	}
	got, err := a.run(context.Background(), "check")
	if err != nil || read != 3 || got.Rows[0].Input != 40 || loadState(a.root).Sources["claude"] != "latest" {
		t.Fatal(err, read, got)
	}
	if runtime.GOOS != "windows" {
		if err := filepath.Walk(a.root, func(path string, info os.FileInfo, err error) error {
			if err == nil && info.Mode().Perm()&0077 != 0 {
				t.Errorf("%s is not private", filepath.Base(path))
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	lock, err := lockCache(a.root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.run(context.Background(), "clear"); err == nil {
		t.Fatal("clear raced with scan")
	}
	lock.Close()
	put(t, filepath.Join(a.root, "WebView2", "keep"), "keep")
	put(t, filepath.Join(a.root, ".usage-note"), "keep")
	put(t, filepath.Join(a.root, ".usage-1234"), "incomplete")
	put(t, filepath.Join(a.root, "usage-v1.json"), "legacy")
	if _, err := a.run(context.Background(), "clear"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"parser", "usage-v1.json", stateName, ".usage-1234"} {
		if _, err := os.Stat(filepath.Join(a.root, name)); !os.IsNotExist(err) {
			t.Fatal("not cleared", name)
		}
	}
	if _, err := os.Stat(filepath.Join(a.root, ".usage-note")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(a.root, "WebView2", "keep")); err != nil {
		t.Fatal(err)
	}
}
