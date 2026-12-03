package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/internal/logging"
	"github.com/777genius/agent-notifications/internal/testenv"
)

// Engine-package warnings, such as failed backup pruning, reach a log in the
// app's own cache folder. The logger initialises once per process.
func TestInitLog(t *testing.T) {
	if logging.File() != nil {
		t.Skip("the logger is already initialised in this process")
	}
	testenv.Set(t, t.TempDir())
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := initLog(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logging.Close() }) // Windows cannot remove an open file
	logging.Warn("pruning failed")
	data, err := os.ReadFile(filepath.Join(cache, "agent-chime", "notification-debug.log"))
	if err != nil || !strings.Contains(string(data), "pruning failed") {
		t.Fatalf("log %q: %v", data, err)
	}
}

// SendTest refuses in plain words, from the state of the engine it would use,
// before running anything. Absent, original and helper-less engines never run.
func TestSendTestRefusals(t *testing.T) {
	claude := func(s engine.State) engine.Install { return engine.Install{Agent: "claude", State: s} }
	codex := func(s engine.State) engine.Install { return engine.Install{Agent: "codex", State: s} }
	for name, tc := range map[string]struct {
		installs []engine.Install
		agent    string
		want     string
	}{
		"agent without helper": {[]engine.Install{claude(engine.NoHelper), codex(engine.Absent)}, "claude", "Send test needs the notification helper, which isn't installed yet."},
		"agent original":       {[]engine.Install{claude(engine.Original), codex(engine.Absent)}, "claude", "Send test needs the Agent Chime build. This agent runs the original release."},
		"agent absent":         {[]engine.Install{claude(engine.Absent), codex(engine.Absent)}, "codex", "Send test needs the engine, which isn't installed."},
		"all, none ready":      {[]engine.Install{claude(engine.Original), codex(engine.NoHelper)}, "", "Send test needs the notification helper, which isn't installed yet."},
		"all, only original":   {[]engine.Install{claude(engine.Absent), codex(engine.Original)}, "", "Send test needs the Agent Chime build. This agent runs the original release."},
		"all, none installed":  {[]engine.Install{claude(engine.Absent), codex(engine.Absent)}, "", "No engine found. Send test needs the Agent Chime build: see Setup."},
	} {
		a := &App{installs: tc.installs}
		if err := a.SendTest(tc.agent, "question"); err == nil || err.Error() != tc.want {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
