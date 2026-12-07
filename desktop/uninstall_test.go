package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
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
	for _, agent := range []string{"claude", "gemini"} {
		if _, err := app.SetUp(agent); err != nil {
			t.Fatal(err)
		}
	}
	var started [][]string
	asked := 0
	app.confirm = func() bool { asked++; return true }
	app.start = func(name string, args ...string) error {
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
	// Gemini CLI first, Claude Code last; each Remove ran once.
	at := func(match func(c []string) bool) int { return slices.IndexFunc(calls, match) }
	gem := at(func(c []string) bool { return len(c) > 1 && c[1] == "setup-gemini" })
	cl := at(func(c []string) bool { return c[0] == claude && c[1] == "plugin" && c[2] == "uninstall" })
	if asked != 1 || gem < 0 || cl < gem {
		t.Fatalf("asked %d, gemini at %d, claude at %d: %q", asked, gem, cl, calls)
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
	app.start = func(string, ...string) error { started++; return nil }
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
	app.start = func(_ string, a ...string) error { args = a; return nil }
	app.confirm = func() bool { return true }
	if err := app.Uninstall(); err != nil || !slices.Contains(args, "--original") || args[0] != script {
		t.Fatalf("Uninstall = %v, args %q", err, args)
	}
}
