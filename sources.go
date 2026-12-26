package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Mirrors clients.rs and scanner.rs in Tokscale 4.26.1. Resolve on each
// check, including roots that did not exist when the window opened.
type roots map[string][]string

func sourceRoots(home string, getenv func(string) string) (roots, error) {
	var discoveryErr error
	readDir := func(dir string) []os.DirEntry {
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			discoveryErr = err
		}
		return entries
	}
	join := filepath.Join
	under := func(name string) string { return join(home, name) }
	env := func(key, fallback string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			if strings.HasPrefix(v, "~/") {
				return under(v[2:])
			}
			return v
		}
		return under(fallback)
	}
	data := env("XDG_DATA_HOME", ".local/share")
	codex := env("CODEX_HOME", ".codex")
	claude := env("CLAUDE_CONFIG_DIR", ".claude")
	copilot := env("COPILOT_HOME", ".copilot")
	magpie := join(env("XDG_CONFIG_HOME", ".config"), "magpie/usage.jsonl")
	r := roots{
		"codex":     {join(codex, "sessions"), join(codex, "archived_sessions"), join(env("OPENCODEX_HOME", ".opencodex"), "usage.jsonl"), magpie},
		"claude":    {join(claude, "projects"), join(claude, "transcripts")},
		"opencode":  {join(data, "opencode/storage/message")},
		"gemini":    {join(env("GEMINI_CLI_HOME", ".gemini"), "tmp")},
		"workbuddy": {under(".workbuddy"), under(".workbuddy-ai")},
		"codebuddy": {under(".codebuddy/projects")},
		"zcode":     {under(".zcode/projects")},
		"dsh":       {join(env("DSH_HOME", ".dsh"), "sessions")},
		"kimi":      {under(".kimi/sessions"), join(env("KIMI_CODE_HOME", ".kimi-code"), "sessions")},
		"qwen":      {under(".qwen/projects")},
		"pi":        {under(".pi/agent/sessions")},
		"openclaw":  {under(".openclaw/agents"), under(".clawdbot/agents"), under(".moltbot/agents"), under(".moldbot/agents")},
		"cline":     {under(".cline/data/sessions")},
		"copilot":   {join(copilot, "otel"), join(copilot, "session-state")},
		"droid":     {under(".factory/sessions")},
		"kiro":      {under(".kiro/sessions")},
		"reasonix":  {under(".reasonix/stats")},
		"qoder":     {join(env("QODER_CONFIG_DIR", ".qoder"), "projects"), join(env("QODERCN_CONFIG_DIR", ".qoder-cn"), "projects")},
		"omp":       {under(".omp/agent/sessions"), magpie},
	}
	add := func(id string, paths ...string) { r[id] = append(r[id], paths...) }
	// Enumerate just the matching children. Do not walk arbitrary project,
	// application-support, editor-extension or user data directories.
	glob := func(id, base, pattern string) {
		list := readDir(base)
		for _, d := range list {
			if ok, _ := filepath.Match(pattern, strings.ToLower(d.Name())); ok {
				add(id, join(base, d.Name()))
			}
		}
	}
	db := func(id string, paths ...string) {
		for _, path := range paths {
			add(id, path, path+"-wal", path+"-shm", path+"-journal")
		}
	}
	db("zcode", under(".zcode/cli/db/db.sqlite"))
	db("copilot", join(copilot, "data.db"), join(copilot, "session-store.db"))
	db("kilo", join(data, "kilo/kilo.db"))
	db("kiro", under(".local/share/kiro-cli/data.sqlite3"), under("Library/Application Support/kiro-cli/data.sqlite3"))
	db("goose", join(data, "goose/sessions/sessions.db"), under(".local/share/Block/goose/sessions/sessions.db"), under("Library/Application Support/goose/sessions/sessions.db"), under("Library/Application Support/Block/goose/sessions/sessions.db"))
	db("zed", join(data, "zed/threads/threads.db"), under("Library/Application Support/Zed/threads/threads.db"))
	glob("opencode", join(data, "opencode"), "opencode*.db*")
	if v := getenv("GOOSE_PATH_ROOT"); v != "" {
		db("goose", join(v, "data/sessions/sessions.db"))
	}
	if v := getenv("COPILOT_OTEL_FILE_EXPORTER_PATH"); v != "" {
		add("copilot", v)
	}
	for key, suffix := range map[string]string{"CLINE_SESSION_DATA_DIR": "", "CLINE_DATA_DIR": "sessions", "CLINE_DIR": "data/sessions"} {
		if v := getenv(key); v != "" {
			add("cline", join(v, suffix))
		}
	}
	for _, key := range []string{"REASONIX_STATE_HOME", "REASONIX_HOME"} {
		if v := getenv(key); v != "" {
			add("reasonix", join(os.Expand(v, getenv), "stats"))
		}
	}
	headless := []string{under(".config/tokscale/headless"), under("Library/Application Support/tokscale/headless")}
	if v := getenv("TOKSCALE_HEADLESS_DIR"); v != "" {
		headless = []string{v}
	}
	for _, dir := range headless {
		for _, id := range []string{"codex", "mcode"} {
			add(id, join(dir, id))
		}
	}
	for _, extra := range strings.Split(getenv("TOKSCALE_EXTRA_DIRS"), ",") {
		id, path, ok := strings.Cut(extra, ":")
		if ok && strings.TrimSpace(path) != "" {
			add(strings.TrimSpace(id), strings.TrimSpace(path))
		}
	}

	children := func(dir string, f func(string)) {
		list := readDir(dir)
		for _, d := range list {
			if d.IsDir() {
				f(join(dir, d.Name()))
			}
		}
	}
	for _, dir := range []string{under("AppData/Roaming"), under(".config"), under("Library/Application Support"), env("APPDATA", "AppData/Roaming"), env("XDG_CONFIG_HOME", ".config")} {
		add("claude", join(dir, "Claude/local-agent-mode-sessions"), join(dir, "Claude/claude-code-sessions"))
		add("kiro", join(dir, "Kiro/User/globalStorage/kiro.kiroagent"), join(dir, "kiro/User/globalStorage/kiro.kiroagent"))
		add("reasonix", join(dir, "reasonix/stats"))
		add("copilot", join(dir, "Code/User/globalStorage/emptyWindowChatSessions"))
		children(join(dir, "Code/User/workspaceStorage"), func(p string) { add("copilot", join(p, "chatSessions")) })
		for id, ext := range map[string]string{"cline": "saoudrizwan.claude-dev", "roocode": "rooveterinaryinc.roo-cline", "kilocode": "kilocode.kilo-code"} {
			for _, code := range []string{join(dir, "Code"), under(".vscode-server/data")} {
				add(id, join(code, "User/globalStorage", ext, "tasks"))
			}
		}
		db("goose", join(dir, "Block/goose/data/sessions/sessions.db"))
		children(join(dir, "orca/managed-data-accounts/opencode"), func(p string) {
			root := join(p, "data/opencode")
			glob("opencode", root, "opencode*.db*")
			add("opencode", join(root, "storage/message"))
		})
		children(dir, func(p string) {
			name := strings.ToLower(filepath.Base(p))
			if strings.HasPrefix(name, "com.qoder.") || strings.HasPrefix(name, "com.qodercn.") {
				db("qoder", join(p, "sessionMigration.sqlite"))
			}
		})
		for _, app := range []string{"Code", "CodeBuddy CN"} {
			add("codebuddy", join(dir, app, "logs"))
		}
		share := join(dir, "kimi-desktop/daimon-share")
		var config struct{ ShareDir string }
		readConfig(join(dir, "kimi-desktop/daimon-storage.json"), &config)
		if config.ShareDir != "" {
			share = config.ShareDir
		}
		add("kimi", join(share, "daimon/runtime/kimi-code/home/sessions"))
	}
	local := env("LOCALAPPDATA", "AppData/Local")
	for _, dir := range []string{local, under("AppData/Local"), under("Library/Application Support")} {
		add("codebuddy", join(dir, "CodeBuddyExtension/Logs/VSCode"), join(dir, "CodeBuddyExtension/Logs/CodeBuddyIDE"))
		db("zed", join(dir, "Zed/threads/threads.db"))
	}
	for _, dir := range []string{env("HERMES_HOME", ".hermes"), join(local, "hermes"), under("AppData/Local/hermes")} {
		db("hermes", join(dir, "state.db"))
		children(join(dir, "profiles"), func(p string) { db("hermes", join(p, "state.db")) })
	}
	children(under(".cc-mirror"), func(dir string) {
		file := join(dir, "variant.json")
		var v struct{ ConfigDir string }
		readConfig(file, &v)
		p := v.ConfigDir
		switch {
		case p == "":
			p = join(dir, "config")
		case strings.HasPrefix(p, "~/"):
			p = under(p[2:])
		case !filepath.IsAbs(p):
			p = join(dir, p)
		}
		add("claude", file, join(p, "projects"))
	})
	for _, dir := range []string{env("CRUSH_GLOBAL_DATA", ".local/share/crush"), join(data, "crush"), join(local, "crush"), under("AppData/Local/crush")} {
		file := join(dir, "projects.json")
		add("crush", file)
		var registry struct {
			Projects []struct {
				Path    string
				DataDir string `json:"data_dir"`
			}
		}
		readConfig(file, &registry)
		for _, project := range registry.Projects {
			p := project.DataDir
			if !filepath.IsAbs(p) {
				p = join(project.Path, p)
			}
			if p != "" {
				db("crush", join(p, "crush.db"))
			}
		}
	}
	return r, discoveryErr
}

func readConfig(path string, out any) {
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, out)
	}
}

// Ignore unrelated editor activity and scratch files in broad session roots.
func sourceFile(id, path, name string) bool {
	switch id {
	case "codex":
		return strings.Contains(name, ".jsonl")
	case "claude":
		return strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".jsonl.zst") || strings.HasSuffix(name, ".meta.json")
	case "codebuddy":
		lower := strings.ToLower(path)
		return strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".log") && (strings.Contains(lower, "codebuddyextension") || strings.Contains(lower, "tencent-cloud.coding-copilot"))
	case "opencode", "cline", "kilocode", "roocode":
		return strings.HasSuffix(name, ".json")
	case "gemini":
		return strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".json")
	case "dsh":
		return strings.Contains(name, ".jsonl")
	case "workbuddy":
		return strings.HasPrefix(name, "workbuddy.db") || strings.HasSuffix(name, ".jsonl") && strings.Contains(filepath.ToSlash(path), "/projects/")
	case "zcode", "pi", "omp", "qwen", "reasonix", "qoder", "copilot":
		return strings.HasSuffix(name, ".jsonl")
	}
	return true
}

type stamps map[string]string

var emptyDigest = fmt.Sprintf("%x", sha256.Sum256(nil))

// Only digests are persisted. The engine owns transcript parsing, including
// archive formats and deduplication. A cold calibration covers metadata ties.
func inventory(ctx context.Context, home string, getenv func(string) string) (stamps, error) {
	roots, err := sourceRoots(home, getenv)
	if err != nil {
		return nil, err
	}
	result := stamps{}
	for _, id := range strings.Split(clients, ",") {
		hash := sha256.New()
		dbHash := sha256.New()
		paths := roots[id]
		slices.Sort(paths)
		for _, root := range slices.Compact(paths) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if resolved, err := filepath.EvalSymlinks(root); err == nil {
				root = resolved
			}
			err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
				if os.IsNotExist(err) {
					return nil
				}
				if err != nil {
					return err
				}
				if d.IsDir() {
					if id == "codebuddy" && filepath.Base(filepath.Dir(path)) == "exthost" && !strings.EqualFold(d.Name(), "Tencent-Cloud.coding-copilot") {
						return filepath.SkipDir
					}
					return ctx.Err()
				}
				if path != root && !sourceFile(id, path, d.Name()) {
					return nil
				}
				info, err := os.Stat(path)
				if os.IsNotExist(err) {
					return nil
				}
				if err != nil {
					return err
				}
				if !info.Mode().IsRegular() {
					return nil
				}
				line := fmt.Sprintf("%q %d %d %d\n", path, info.Size(), info.ModTime().UnixNano(), info.Mode())
				hash.Write([]byte(line))
				if id == "opencode" && strings.Contains(d.Name(), ".db") {
					dbHash.Write([]byte(line))
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
		if id == "opencode" {
			result["opencode-db"] = fmt.Sprintf("%x", dbHash.Sum(nil))
		}
		result[id] = fmt.Sprintf("%x", hash.Sum(nil))
	}
	return result, nil
}
