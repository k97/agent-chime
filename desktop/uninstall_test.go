package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/desktop/engine"
)

func fakeScript(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "uninstall.sh")
	if err := os.WriteFile(path, []byte("#!/bin/bash\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENT_CHIME_UNINSTALL_SCRIPT", path)
	return path
}

func TestUninstallNoScript(t *testing.T) {
	var calls [][]string
	app, _, _ := claudeApp(t, &calls)
	t.Setenv("AGENT_CHIME_UNINSTALL_SCRIPT", "")
	app.confirm = func() bool { t.Fatal("asked"); return false }
	if _, err := app.SetUp("claude"); err != nil {
		t.Fatal(err)
	}
	calls = nil
	if err := app.Uninstall(); err == nil || err.Error() != "This build has no uninstaller." || len(calls) != 0 || app.CanUninstall() {
		t.Fatalf("Uninstall = %v, calls %q", err, calls)
	}
}

func TestUninstallRemovesThenStarts(t *testing.T) {
	var calls [][]string
	app, claude, _ := claudeApp(t, &calls)
	script := fakeScript(t)
	_, gemini := openCodeGemini(t)
	if err := os.MkdirAll(gemini, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"claude", "gemini", "antigravity"} {
		if _, err := app.SetUp(agent); err != nil {
			t.Fatal(err)
		}
	}
	var started [][]string
	asked := 0
	app.confirm = func() bool { asked++; return true }
	app.start = func(_, name string, args ...string) error {
		started = append(started, append([]string{name}, args...))
		return nil
	}
	calls = nil
	if !app.CanUninstall() {
		t.Fatal("CanUninstall is false")
	}
	if err := app.Uninstall(); err != nil {
		t.Fatal(err)
	}
	// Gemini CLI, then Antigravity, Claude Code last; each Remove ran once.
	at := func(match func(c []string) bool) int { return slices.IndexFunc(calls, match) }
	gem := at(func(c []string) bool { return len(c) > 1 && c[1] == "setup-gemini" })
	agy := at(func(c []string) bool { return len(c) > 1 && c[1] == "setup-antigravity" })
	cl := at(func(c []string) bool { return c[0] == claude && c[1] == "plugin" && c[2] == "uninstall" })
	if asked != 1 || gem < 0 || agy < gem || cl < agy {
		t.Fatalf("asked %d, gemini at %d, antigravity at %d, claude at %d: %q", asked, gem, agy, cl, calls)
	}
	exe, _ := os.Executable()
	want := []string{"/bin/bash", script, "--yes", "--wait-pid", strconv.Itoa(os.Getpid()), "--app", filepath.Dir(filepath.Dir(filepath.Dir(exe))), "--claude", claude}
	if len(started) != 1 || !slices.Equal(started[0], want) {
		t.Fatalf("started %q, want %q", started, want)
	}
}

func TestUninstallCancelAndOriginal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS only")
	}
	var calls [][]string
	app, _, _ := claudeApp(t, &calls)
	script := fakeScript(t)
	started := 0
	app.start = func(string, string, ...string) error { started++; return nil }
	app.confirm = func() bool { return false }
	calls = nil
	if err := app.Uninstall(); err != nil || started != 0 || len(calls) != 0 {
		t.Fatalf("cancelled: %v, started %d, calls %q", err, started, calls)
	}
	// The original's Claude plugin is here: no Remove for the others, and --original is passed.
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	plugins := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "plugins")
	if err := os.MkdirAll(plugins, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugins, "installed_plugins.json"), []byte(`{"version":2,"plugins":{"claude-notifications-go@claude-notifications-go":[{"scope":"user"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var args []string
	app.start = func(_, _ string, a ...string) error { args = a; return nil }
	app.confirm = func() bool { return true }
	if err := app.Uninstall(); err != nil || !slices.Contains(args, "--original") || args[0] != script {
		t.Fatalf("Uninstall = %v, args %q", err, args)
	}
}

// A failed Remove does not stop the uninstaller; the errors go to the log first.
func TestUninstallRemoveFailureStillStarts(t *testing.T) {
	var calls [][]string
	app, _, _ := claudeApp(t, &calls)
	fakeScript(t)
	if _, err := app.SetUp("claude"); err != nil {
		t.Fatal(err)
	}
	run := app.run
	app.run = func(ctx context.Context, bin string, env []string, args ...string) (string, error) {
		if slices.Contains(args, "uninstall") {
			return "", errors.New("plugin uninstall failed")
		}
		return run(ctx, bin, env, args...)
	}
	app.confirm = func() bool { return true }
	var note string
	started := 0
	app.start = func(n, _ string, _ ...string) error { note = n; started++; return nil }
	if err := app.Uninstall(); err != nil || started != 1 || !strings.HasPrefix(note, "Remove errors: ") {
		t.Fatalf("Uninstall = %v, started %d, note %q", err, started, note)
	}
}

func TestStartDetachedWritesNoteToLog(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("HOME", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := startDetached("Remove errors: x", "/bin/echo", "hi"); err != nil {
		t.Fatal(err)
	}
	dir, _ := os.UserCacheDir()
	for i := 0; i < 50; i++ {
		if b, _ := os.ReadFile(filepath.Join(dir, "agent-chime-uninstall.log")); strings.Contains(string(b), "hi") {
			if !strings.HasPrefix(string(b), "Remove errors: x\n") {
				t.Fatalf("log %q", b)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no output in the log")
}

// --original reflects the state before the Removes, even if a Remove drops the evidence.
func TestUninstallOriginalReadBeforeRemoves(t *testing.T) {
	var calls [][]string
	app, _, _ := claudeApp(t, &calls)
	fakeScript(t)
	if _, err := app.SetUp("claude"); err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	plugins := filepath.Join(engine.AgentDir("claude", home, os.Getenv), "plugins")
	if err := os.MkdirAll(plugins, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(plugins, "installed_plugins.json")
	if err := os.WriteFile(marker, []byte(`{"version":2,"plugins":{"claude-notifications-go@agent-chime":[{"scope":"user"}],"claude-notifications-go@claude-notifications-go":[{"scope":"user"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	removed := false
	run := app.run
	app.run = func(ctx context.Context, bin string, env []string, args ...string) (string, error) {
		if slices.Contains(args, "uninstall") {
			removed = os.Remove(marker) == nil
		}
		return run(ctx, bin, env, args...)
	}
	app.confirm = func() bool { return true }
	var args []string
	app.start = func(_, _ string, a ...string) error { args = a; return nil }
	if err := app.Uninstall(); err != nil || !removed || !slices.Contains(args, "--original") {
		t.Fatalf("Uninstall = %v, a Remove dropped the marker: %v, args %q", err, removed, args)
	}
}

// The Codex copy is read as ours before the Removes, whose last one deletes plugin.json; the
// flag goes to the script only when what they leave is folders and an untouched shipped template.
func TestUninstallCodexSkeleton(t *testing.T) {
	template, err := os.ReadFile(filepath.Join("..", "config", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	ours := `{"name":"claude-notifications-go","homepage": "https://github.com/k97/agent-chime"}`
	for _, tc := range []struct {
		name, plugin, config, extra string
		original, symlink, want     bool
	}{
		{name: "ours, template", plugin: ours, config: string(template), want: true},
		{name: "ours, no config", plugin: ours, want: true},
		{name: "ours, edited config", plugin: ours, config: `{"custom":true}`},
		{name: "ours, unknown file", plugin: ours, config: string(template), extra: "sounds/packs/a/mine.wav"},
		{name: "ours, config a symlink to the template", plugin: ours, symlink: true},
		{name: "the original's copy", plugin: `{"name":"claude-notifications-go","author":{"name":"777genius"}}`, config: string(template)},
		{name: "the original is here", plugin: ours, config: string(template), original: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls [][]string
			app, _, _ := claudeApp(t, &calls)
			fakeScript(t)
			if _, err := app.SetUp("claude"); err != nil {
				t.Fatal(err)
			}
			t.Setenv("CODEX_HOME", t.TempDir())
			copyDir := filepath.Join(os.Getenv("CODEX_HOME"), "claude-notifications-go")
			plugin := filepath.Join(copyDir, ".claude-plugin", "plugin.json")
			files := map[string]string{".claude-plugin/plugin.json": tc.plugin, "config/config.json.lock": ""}
			if tc.config != "" {
				files["config/config.json"] = tc.config
			}
			if tc.extra != "" {
				files[tc.extra] = "x"
			}
			for name, body := range files {
				p := filepath.Join(copyDir, filepath.FromSlash(name))
				if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o700), os.WriteFile(p, []byte(body), 0o600)); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.MkdirAll(filepath.Join(copyDir, "bin"), 0o700); err != nil {
				t.Fatal(err)
			}
			if tc.symlink {
				target, _ := filepath.Abs(filepath.Join("..", "config", "config.json"))
				if err := os.Symlink(target, filepath.Join(copyDir, "config", "config.json")); err != nil {
					t.Fatal(err)
				}
			}
			if tc.original {
				home, _ := os.UserHomeDir()
				plugins := filepath.Join(engine.AgentDir("claude", home, os.Getenv), "plugins")
				if err := errors.Join(os.MkdirAll(plugins, 0o700), os.WriteFile(filepath.Join(plugins, "installed_plugins.json"), []byte(`{"version":2,"plugins":{"claude-notifications-go@agent-chime":[{"scope":"user"}],"claude-notifications-go@claude-notifications-go":[{"scope":"user"}]}}`), 0o600)); err != nil {
					t.Fatal(err)
				}
			}
			run := app.run
			app.run = func(ctx context.Context, bin string, env []string, args ...string) (string, error) {
				if slices.Contains(args, "uninstall") { // as the last consumer's removal does
					_ = os.Remove(plugin)
				}
				return run(ctx, bin, env, args...)
			}
			app.confirm = func() bool { return true }
			var args []string
			app.start = func(_, _ string, a ...string) error { args = a; return nil }
			if err := app.Uninstall(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(plugin); !os.IsNotExist(err) {
				t.Fatalf("no Remove deleted plugin.json: %v", err)
			}
			if got := slices.Contains(args, "--codex-copy-ours"); got != tc.want {
				t.Fatalf("--codex-copy-ours passed: %v, want %v: %q", got, tc.want, args)
			}
		})
	}
}
