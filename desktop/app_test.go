package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/internal/observertest"
	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/internal/logging"
	"github.com/777genius/agent-notifications/internal/sounds"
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
		"agent original":       {[]engine.Install{claude(engine.Original), codex(engine.Absent)}, "claude", "Send test needs the Agent Chime build. This agent runs an older engine."},
		"agent absent":         {[]engine.Install{claude(engine.Absent), codex(engine.Absent)}, "codex", "Send test needs the engine, which isn't installed."},
		"all, none ready":      {[]engine.Install{claude(engine.Original), codex(engine.NoHelper)}, "", "Send test needs the notification helper, which isn't installed yet."},
		"all, only original":   {[]engine.Install{claude(engine.Absent), codex(engine.Original)}, "", "Send test needs the Agent Chime build. This agent runs an older engine."},
		"all, none installed":  {[]engine.Install{claude(engine.Absent), codex(engine.Absent)}, "", "No engine found. Send test needs the Agent Chime build: see Preferences."},
	} {
		a := &App{installs: tc.installs}
		if err := a.SendTest(tc.agent, "question"); err == nil || err.Error() != tc.want {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestSoundListQoderHasNoPacks(t *testing.T) {
	testenv.Set(t, t.TempDir())
	control, _ := observertest.Qoder(t, true, "/engine", "binding")
	root := t.TempDir()
	for _, name := range []string{"question.mp3", "packs/x/pop.mp3"} {
		writeSound(t, root, name)
	}
	app := &App{controlRoot: control, installs: []engine.Install{{Agent: "claude", Root: root, State: engine.Absent}}}
	bundled := func(agent string) (found []string) {
		list, err := app.SoundList(agent)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range list {
			if rest, ok := strings.CutPrefix(s.Path, "${AGENT_NOTIFICATIONS_ROOT}/sounds/"); ok {
				found = append(found, rest)
			}
		}
		return found
	}
	if got := bundled("claude"); !slices.Equal(got, []string{"question.mp3", "packs/x/pop.mp3"}) {
		t.Fatalf("claude: %v", got)
	}
	if got := bundled("qoder"); !slices.Equal(got, []string{"question.mp3"}) {
		t.Fatalf("qoder: %v", got)
	}
	// Qoder reads the shared file, validated against the first engine found.
	v, err := app.Load("qoder")
	if err != nil || v.Agent != "qoder" {
		t.Fatalf("Load = %+v, %v", v, err)
	}
	if _, err = app.Save("qoder", v.Revision, []settings.Change{{Status: "question", Field: "title", Value: []byte(`"q"`)}}); err != nil {
		t.Fatal(err)
	}
	if err := app.Play("qoder", "x", 1); err != errNoEngine { // any engine plays; here there is none
		t.Fatalf("Play = %v", err)
	}
}

func TestPiReadsItsOwnFileAndRuntime(t *testing.T) {
	testenv.Set(t, t.TempDir())
	control, config := observertest.Pi(t, true)
	if err := os.WriteFile(config, []byte(`{"schemaVersion":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app := &App{controlRoot: control, installs: []engine.Install{}}
	found, err := app.Observers()
	if err != nil || len(found) != 1 {
		t.Fatal(found, err)
	}
	writeSound(t, found[0].RuntimeRoot, "pi-only.mp3")
	v, err := app.Load("pi")
	if err != nil || v.Path != config {
		t.Fatalf("Load = %+v, %v", v, err)
	}
	if v, err = app.Save("pi", v.Revision, []settings.Change{{Field: "enabled", Value: []byte("false")}}); err != nil || v.DesktopEnabled {
		t.Fatalf("Save = %+v, %v", v, err)
	}
	list, err := app.SoundList("pi")
	if err != nil || !slices.ContainsFunc(list, func(s sounds.SoundInfo) bool { return s.Path == "${AGENT_NOTIFICATIONS_ROOT}/sounds/pi-only.mp3" }) {
		t.Fatalf("SoundList = %v, %v", list, err)
	}
	if err := app.Play("pi", "x", 1); err != errNoEngine {
		t.Fatalf("Play = %v", err)
	}
}

func TestLoadUnmanagedPiReturnsReason(t *testing.T) {
	testenv.Set(t, t.TempDir())
	control, config := observertest.Pi(t, false)
	app := &App{controlRoot: control, installs: []engine.Install{}}
	const reason = "Desktop notifications weren't allowed when Pi was set up. Run its setup again with desktop allowed."
	_, loadErr := app.Load("pi")
	_, saveErr := app.Save("pi", "any", nil)
	_, listErr := app.SoundList("pi")
	for _, err := range []error{loadErr, saveErr, listErr} {
		if err == nil || err.Error() != reason {
			t.Errorf("err = %v", err)
		}
	}
	if _, err := os.Lstat(config); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("settings file: %v", err)
	}
	if _, err := app.Load("qoder"); err == nil || !strings.Contains(err.Error(), "unsupported agent") {
		t.Errorf("unregistered qoder: %v", err)
	}
}

func writeSound(t *testing.T, root, name string) {
	t.Helper()
	path := filepath.Join(root, "sounds", filepath.FromSlash(name))
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte("x"), 0o600)); err != nil {
		t.Fatal(err)
	}
}
