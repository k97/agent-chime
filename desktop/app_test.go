package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/internal/observertest"
	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/internal/config"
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

// Discover names the Codex folder even when no engine is there; bundled sounds
// must not then be reported missing, while the user's own missing file still is.
func TestBundledSoundsNotMissingWithoutEngineFolder(t *testing.T) {
	testenv.Set(t, t.TempDir())
	control, _ := observertest.Qoder(t, true, "/engine", "binding")
	absent := filepath.Join(t.TempDir(), "codex", "claude-notifications-go")
	app := &App{controlRoot: control, installs: []engine.Install{{Agent: "claude", State: engine.Absent}, {Agent: "codex", Root: absent, State: engine.Absent}}}
	missing := func(agent string) (found []string) {
		v, err := app.Load(agent)
		if err != nil {
			t.Fatal(agent, err)
		}
		for _, e := range v.Events {
			if e.SoundMissing {
				found = append(found, e.Status+" "+e.Sound)
			}
		}
		return found
	}
	for _, agent := range []string{"", "codex", "qoder"} {
		if got := missing(agent); len(got) != 0 {
			t.Errorf("%q: %v", agent, got)
		}
	}
	v, err := app.Load("codex")
	if err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(t.TempDir(), "gone.mp3")
	if _, err = app.Save("codex", v.Revision, []settings.Change{{Status: "question", Field: "sound", Value: []byte(`"` + filepath.ToSlash(own) + `"`)}}); err != nil {
		t.Fatal(err)
	}
	if got := missing("codex"); len(got) != 1 || !strings.HasPrefix(got[0], "question ") {
		t.Errorf("own missing file: %v", got)
	}
	// An engine folder that exists keeps reporting a bundled sound it lacks.
	app.installs[1].Root = t.TempDir()
	if got := missing(""); len(got) == 0 {
		t.Error("bundled sound absent from an existing engine folder not reported")
	}
}

// Saving works with no engine folder on disk (root ""), on a fresh profile and on
// a file that stores a bundled placeholder, and never expands the placeholders.
func TestSaveWithoutEngineFolder(t *testing.T) {
	const stored = "${CLAUDE_PLUGIN_ROOT}/sounds/task-complete.mp3"
	for _, existing := range []bool{false, true} {
		for _, agent := range []string{"", "codex", "qoder"} {
			t.Run(fmt.Sprintf("%q existing=%v", agent, existing), func(t *testing.T) {
				testenv.Set(t, t.TempDir())
				control, _ := observertest.Qoder(t, true, "/engine", "binding")
				absent := filepath.Join(t.TempDir(), "codex", "claude-notifications-go")
				app := &App{controlRoot: control, installs: []engine.Install{{Agent: "claude", State: engine.Absent}, {Agent: "codex", Root: absent, State: engine.Absent}}}
				s, err := config.Resolve(config.SnapshotEnv())
				if err != nil {
					t.Fatal(err)
				}
				if existing {
					data := `{"schemaVersion":2,"statuses":{"task_complete":{"sound":"` + stored + `"}}}`
					if err := errors.Join(os.MkdirAll(filepath.Dir(s.Path), 0o700), os.WriteFile(s.Path, []byte(data), 0o600)); err != nil {
						t.Fatal(err)
					}
				}
				list, err := app.SoundList(agent)
				if err != nil {
					t.Fatal(err)
				}
				i := slices.IndexFunc(list, func(s sounds.SoundInfo) bool { return s.Source == "system" })
				if i < 0 {
					t.Skip("no system sounds on this machine")
				}
				system := list[i].Path
				v, err := app.Load(agent)
				if err != nil {
					t.Fatal(err)
				}
				for _, c := range []settings.Change{
					{Status: "question", Field: "enabled", Value: []byte("false")},
					{Field: "volume", Value: []byte("0.4")},
					{Status: "question", Field: "sound", Value: []byte(strconv.Quote(system))},
				} {
					if v, err = app.Save(agent, v.Revision, []settings.Change{c}); err != nil {
						t.Fatalf("save %+v: %v", c, err)
					}
				}
				if v, err = app.Load(agent); err != nil {
					t.Fatal(err)
				}
				byStatus := map[string]settings.Event{}
				for _, e := range v.Events {
					byStatus[e.Status] = e
					if e.SoundMissing {
						t.Errorf("%s reported missing: %s", e.Status, e.Sound)
					}
				}
				q, tc := byStatus["question"], byStatus["task_complete"]
				if q.Enabled || q.Sound != system || v.Volume != 0.4 || !v.SoundEnabled {
					t.Errorf("view after saves: question %+v, volume %v, sound %v", q, v.Volume, v.SoundEnabled)
				}
				if !strings.HasPrefix(tc.Sound, "${") || !strings.HasSuffix(filepath.ToSlash(tc.Sound), "/sounds/task-complete.mp3") {
					t.Errorf("task_complete sound %q", tc.Sound)
				}
				raw, err := os.ReadFile(s.Path)
				if err != nil {
					t.Fatal(err)
				}
				var file any
				if err := json.Unmarshal(raw, &file); err != nil {
					t.Fatal(err)
				}
				var walk func(any)
				walk = func(x any) {
					switch x := x.(type) {
					case map[string]any:
						for _, y := range x {
							walk(y)
						}
					case []any:
						for _, y := range x {
							walk(y)
						}
					case string:
						if strings.Contains(x, "sounds/") && x != system && !strings.HasPrefix(x, "${") {
							t.Errorf("stored sound expanded: %q", x)
						}
					}
				}
				walk(file)
				if strings.Contains(string(raw), absent) || existing && !strings.Contains(string(raw), stored) {
					t.Errorf("stored file:\n%s", raw)
				}
			})
		}
	}
}

// A native Codex plugin without its engine, a managed OpenCode and no Claude Code engine.
func TestCodexPluginNotDownloaded(t *testing.T) {
	home := t.TempDir()
	testenv.Set(t, home)
	codexHome := filepath.Join(home, ".codex")
	plugin := filepath.Join(codexHome, "plugins", "cache", "claude-notifications-go", "claude-notifications-go", "1.51.6")
	for path, data := range map[string]string{
		filepath.Join(codexHome, "config.toml"):                             "[plugins.\"claude-notifications-go@claude-notifications-go\"]\nenabled = true\n",
		filepath.Join(plugin, ".codex-plugin", "plugin.json"):               `{"name":"claude-notifications-go","version":"1.51.6","hooks":"./hooks/hooks-codex.json"}`,
		filepath.Join(plugin, "bin", "codex-hook-wrapper.sh"):               "",
		filepath.Join(plugin, "sounds", "task-complete.mp3"):                "x",
		filepath.Join(plugin, "sounds", "question.mp3"):                     "x",
		filepath.Join(plugin, "sounds", "plan-ready.mp3"):                   "x",
		filepath.Join(plugin, "sounds", "review-complete.mp3"):              "x",
		filepath.Join(plugin, "sounds", "error.mp3"):                        "x",
		filepath.Join(home, ".claude", "plugins", "installed_plugins.json"): `{}`,
	} {
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(data), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	getenv := func(k string) string { return map[string]string{"CODEX_HOME": codexHome}[k] }
	run := func(context.Context, string, []string, ...string) (string, error) {
		t.Fatal("an engine was run")
		return "", nil
	}
	app := &App{controlRoot: observertest.OpenCode(t, true), installs: engine.Discover("darwin", home, getenv, run)}
	if c := app.installs[1]; c.Root != plugin || c.State != engine.NotDownloaded {
		t.Fatalf("codex = %+v", c)
	}
	for _, agent := range []string{"", "codex"} {
		v, err := app.Load(agent)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range v.Events {
			if e.SoundMissing {
				t.Errorf("%q %s missing: %s", agent, e.Status, e.Sound)
			}
		}
		list, err := app.SoundList(agent)
		if err != nil || !slices.ContainsFunc(list, func(s sounds.SoundInfo) bool { return s.Path == "${AGENT_NOTIFICATIONS_ROOT}/sounds/task-complete.mp3" }) {
			t.Errorf("%q sound list: %v, %v", agent, list, err)
		}
		if err := app.Play(agent, "${AGENT_NOTIFICATIONS_ROOT}/sounds/task-complete.mp3", 1); err == nil || !strings.Contains(err.Error(), "installed without it") {
			t.Errorf("%q Play = %v", agent, err)
		}
		if err := app.SendTest(agent, "question"); err == nil || !strings.Contains(err.Error(), "installed without it") {
			t.Errorf("%q SendTest = %v", agent, err)
		}
	}
	// The OpenCode fixture is a linux engine, so on a Mac it reads as damaged; the frontend checks cover it managed.
	got := report("test", "web", app.installs, nil, nil, home, getenv, run)
	for _, want := range []string{"State: not-downloaded", "Folder: ~/.codex/plugins/cache/claude-notifications-go/claude-notifications-go/1.51.6",
		"Codex: the plugin is installed without its engine, so it may not notify you", "Hooks: plugin enabled in config.toml", "Claude Code: engine not found"} {
		if !strings.Contains(got, filepath.FromSlash(want)) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, wrong := range []string{"Codex: engine not found", "file missing", "Version:"} {
		if strings.Contains(got, wrong) {
			t.Errorf("%q in\n%s", wrong, got)
		}
	}
}

func writeSound(t *testing.T, root, name string) {
	t.Helper()
	path := filepath.Join(root, "sounds", filepath.FromSlash(name))
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte("x"), 0o600)); err != nil {
		t.Fatal(err)
	}
}
