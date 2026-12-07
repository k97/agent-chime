package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/codexsetup"
	"github.com/777genius/agent-notifications/internal/testenv"
)

func TestParseSetupCodexRemove(t *testing.T) {
	opts, err := parseSetupCodexOptions([]string{"--remove", "--codex-home", "h", "--control-root", "c"})
	if err != nil || !opts.remove || opts.configure || opts.codexHome != "h" || opts.controlRoot != "c" {
		t.Fatalf("opts %+v err %v", opts, err)
	}
	for _, flag := range []string{"--print", "--dry-run", "--agent-notify"} {
		_, err := parseSetupCodexOptions([]string{"--remove", flag})
		if err == nil || !strings.Contains(err.Error(), "--remove") || !strings.Contains(err.Error(), flag) {
			t.Errorf("--remove %s: err %v", flag, err)
		}
	}
	if _, err := parseSetupCodexOptions([]string{"--remove", "--plugin-root", "p"}); err == nil || !strings.Contains(err.Error(), "--plugin-root") {
		t.Errorf("--plugin-root: err %v", err)
	}
}

func removeFixture(t *testing.T) (home, control string) {
	t.Helper()
	testenv.Set(t, t.TempDir())
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(base, "bundle")
	for _, name := range []string{"hook-wrapper.sh", "codex-hook-wrapper.sh", "codex-hook-wrapper.cmd"} {
		e2eWrite(t, filepath.Join(bundle, "bin", name), e2eRead(t, filepath.Join(repoRoot(t), "bin", name)))
	}
	e2eWrite(t, filepath.Join(bundle, ".claude-plugin/plugin.json"), []byte(`{"name":"claude-notifications-go","version":"9.9.9"}`))
	home, control = filepath.Join(base, "codex"), filepath.Join(base, "control")
	e2eWrite(t, filepath.Join(home, "hooks.json"), []byte(`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo foreign","timeout":5}]}]}}`))
	if _, err := codexsetup.Run(codexsetup.Options{CodexHome: home, ControlRoot: control, PluginRoot: bundle}); err != nil {
		t.Fatal(err)
	}
	return home, control
}

func TestSetupCodexRemoveLeavesForeignHooks(t *testing.T) {
	home, control := removeFixture(t)
	if !codexsetup.HasManagedHooks(home) {
		t.Fatal("fixture did not register hooks")
	}
	var out bytes.Buffer
	if err := removeSetupCodex(setupCodexOptions{codexHome: home, controlRoot: control, remove: true}, &out); err != nil {
		t.Fatal(err)
	}
	hooks := string(e2eRead(t, filepath.Join(home, "hooks.json")))
	if codexsetup.HasManagedHooks(home) || !strings.Contains(hooks, "echo foreign") || strings.Contains(hooks, "codex-hook-wrapper") {
		t.Fatalf("hooks after removal: %s", hooks)
	}
	if !strings.HasPrefix(out.String(), "Codex notifications removed.") || !strings.Contains(out.String(), "preserved:   1 hook handler(s)") {
		t.Fatalf("output %q", out.String())
	}
}

func TestSetupCodexRemoveUnknownRecordLeavesHooks(t *testing.T) {
	home, control := removeFixture(t)
	other := filepath.Join(filepath.Dir(control), "other-control")
	err := removeSetupCodex(setupCodexOptions{codexHome: home, controlRoot: other, remove: true}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "left in place") || !codexsetup.HasManagedHooks(home) {
		t.Fatalf("err %v, managed %v", err, codexsetup.HasManagedHooks(home))
	}
}

func TestSetupCodexRemoveNothingInstalled(t *testing.T) {
	testenv.Set(t, t.TempDir())
	base := t.TempDir()
	if err := removeSetupCodex(setupCodexOptions{codexHome: filepath.Join(base, "codex"), controlRoot: filepath.Join(base, "control"), remove: true}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}
