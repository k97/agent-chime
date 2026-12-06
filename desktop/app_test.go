package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/internal/codexrecord"
	"github.com/777genius/agent-notifications/desktop/internal/observertest"
	"github.com/777genius/agent-notifications/desktop/internal/setuptest"
	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/desktop/setup"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/installruntime"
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
	plugin := filepath.Join(codexHome, "plugins", "cache", "claude-notifications-go", "claude-notifications-go", codexrecord.Version)
	codexrecord.Plugin(t, codexHome, true)
	if err := errors.Join(os.MkdirAll(filepath.Join(home, ".claude", "plugins"), 0o700), os.WriteFile(filepath.Join(home, ".claude", "plugins", "installed_plugins.json"), []byte(`{}`), 0o600)); err != nil {
		t.Fatal(err)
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

// setupApp isolates the environment and gives an App with a temp record and a
// runner that refuses, so refreshing the installs after setup runs no stub. The
// bundle is the repository's own, as AGENT_CHIME_ENGINE_BUNDLE.
func setupApp(t *testing.T) (app *App, codexHome, bundle string) {
	t.Helper()
	root, err := installruntime.CanonicalPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testenv.Set(t, root)
	bundle = setuptest.Bundle(t)
	t.Setenv("AGENT_CHIME_ENGINE_BUNDLE", bundle)
	run := func(context.Context, string, []string, ...string) (string, error) {
		return "", errors.New("no engine runs in tests")
	}
	return &App{controlRoot: filepath.Join(root, "control"), run: run}, os.Getenv("CODEX_HOME"), bundle
}

// bundleVersion makes the bundle look newer or older than what it installed.
func bundleVersion(t *testing.T, bundle, version string) {
	t.Helper()
	path := filepath.Join(bundle, ".claude-plugin", "plugin.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(data), `"version": "`+config.ConsumerVersion+`"`, `"version": "`+version+`"`, 1)
	if changed == string(data) {
		t.Fatal("no version in the bundle's plugin.json")
	}
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
}

const noBundleText = "This copy of Agent Chime has no engine inside. Download it again."

// dropHooks is the user emptying their hooks.json by hand: the engine Agent
// Chime installed stays, which Remove would have deleted.
func dropHooks(t *testing.T, codexHome string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(codexHome, "hooks.json"), []byte(`{"hooks":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func breakBundleVersion(t *testing.T, bundle string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(bundle, ".claude-plugin", "plugin.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
}

const pluginReason = "A Codex plugin named claude-notifications-go is enabled. Disable it in Codex first, or you may get every notification twice."

func TestActions(t *testing.T) {
	for name, tc := range map[string]struct {
		before func(t *testing.T, app *App, codexHome, bundle string)
		want   Actions
	}{
		"no hooks, plugin off": {func(t *testing.T, _ *App, codexHome, _ string) { codexrecord.Plugin(t, codexHome, false) }, Actions{SetUp: "setup"}},
		"hooks, same version (no helper: a test cannot stage one)": {func(t *testing.T, app *App, _, _ string) { mustSetUp(t, app) }, Actions{SetUp: "repair", Remove: true}},
		"hooks, installed older": {func(t *testing.T, app *App, _, bundle string) {
			mustSetUp(t, app)
			bundleVersion(t, bundle, "99.0.0")
		}, Actions{SetUp: "update", Remove: true}},
		"hooks, installed newer": {func(t *testing.T, app *App, _, bundle string) {
			mustSetUp(t, app)
			bundleVersion(t, bundle, "1.0.0")
		}, Actions{Remove: true, Reason: "A newer engine is installed."}},
		"hooks, engine missing": {func(t *testing.T, app *App, codexHome, _ string) {
			mustSetUp(t, app)
			if err := os.Remove(filepath.Join(codexHome, "claude-notifications-go", "bin", "claude-notifications")); err != nil {
				t.Fatal(err)
			}
		}, Actions{SetUp: "repair", Remove: true}},
		"no hooks, installed newer": {func(t *testing.T, app *App, codexHome, bundle string) {
			mustSetUp(t, app)
			dropHooks(t, codexHome)
			bundleVersion(t, bundle, "1.0.0")
		}, Actions{Reason: "A newer engine is installed."}},
		"hooks, bundle version unreadable": {func(t *testing.T, app *App, _, bundle string) {
			mustSetUp(t, app)
			breakBundleVersion(t, bundle)
		}, Actions{Remove: true, Reason: noBundleText}},
		"no hooks, no bundle, engine installed": {func(t *testing.T, app *App, codexHome, _ string) {
			mustSetUp(t, app)
			dropHooks(t, codexHome)
			t.Setenv("AGENT_CHIME_ENGINE_BUNDLE", filepath.Join(t.TempDir(), "missing"))
		}, Actions{Reason: noBundleText}},
		"plugin enabled, no hooks": {func(t *testing.T, _ *App, codexHome, _ string) { codexrecord.Plugin(t, codexHome, true) }, Actions{Reason: pluginReason}},
		"plugin enabled and our hooks": {func(t *testing.T, app *App, codexHome, _ string) {
			mustSetUp(t, app)
			codexrecord.Plugin(t, codexHome, true)
		}, Actions{Remove: true, Reason: pluginReason}},
	} {
		t.Run(name, func(t *testing.T) {
			app, codexHome, bundle := setupApp(t)
			tc.before(t, app, codexHome, bundle)
			tc.want.Folder = codexHome
			if got, err := app.Actions("codex"); err != nil || got != tc.want {
				t.Fatalf("Actions = %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

func mustSetUp(t *testing.T, app *App) {
	t.Helper()
	got, err := app.SetUp("codex")
	if err != nil {
		t.Fatal(err)
	}
	if got.Message+" "+got.NextStep != "Codex is set up. In Codex, open /hooks, trust the Agent Chime entries, then start a new session." {
		t.Fatalf("SetUp = %+v", got)
	}
}

func TestRemove(t *testing.T) {
	app, codexHome, _ := setupApp(t)
	mustSetUp(t, app)
	if _, err := app.Remove("codex"); err != nil {
		t.Fatal(err)
	}
	if got, err := app.Actions("codex"); err != nil || got != (Actions{SetUp: "setup", Folder: codexHome}) {
		t.Fatalf("Actions after Remove = %+v, %v", got, err)
	}
	if _, err := app.Remove("claude"); err == nil {
		t.Fatal("Remove(claude) succeeded")
	}
}

func TestSetUpBlockedByPlugin(t *testing.T) {
	app, codexHome, _ := setupApp(t)
	codexrecord.Plugin(t, codexHome, true)
	if _, err := app.SetUp("codex"); err == nil || err.Error() != pluginReason {
		t.Fatalf("SetUp = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(codexHome, "hooks.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("hooks.json: %v", err)
	}
}

func TestSetUpNamesStaleLock(t *testing.T) {
	app, codexHome, _ := setupApp(t)
	lock := filepath.Join(codexHome, ".claude-notifications-setup.lock")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SetUp("codex"); err == nil || !strings.Contains(err.Error(), lock) {
		t.Fatalf("SetUp = %v", err)
	}
}

func TestSetUpWithoutBundle(t *testing.T) {
	app, _, _ := setupApp(t)
	t.Setenv("AGENT_CHIME_ENGINE_BUNDLE", filepath.Join(t.TempDir(), "missing"))
	if _, err := app.SetUp("codex"); err == nil || err.Error() != "This copy of Agent Chime has no engine inside. Download it again." {
		t.Fatalf("SetUp = %v", err)
	}
}

// Set up never overwrites an engine it cannot tell is older, hooks or not.
func TestSetUpNeverDowngrades(t *testing.T) {
	for name, tc := range map[string]struct {
		drop   bool
		bundle func(t *testing.T, bundle string)
		want   string
	}{
		"newer installed, hooks dropped": {true, func(t *testing.T, b string) { bundleVersion(t, b, "1.0.0") }, "A newer engine is installed."},
		"newer installed, hooks kept":    {false, func(t *testing.T, b string) { bundleVersion(t, b, "1.0.0") }, "A newer engine is installed."},
		"bundle version unreadable":      {false, breakBundleVersion, noBundleText},
	} {
		t.Run(name, func(t *testing.T) {
			app, codexHome, bundle := setupApp(t)
			mustSetUp(t, app)
			if tc.drop {
				dropHooks(t, codexHome)
			}
			installed := filepath.Join(codexHome, "claude-notifications-go")
			before := tree(t, installed)
			tc.bundle(t, bundle)
			if _, err := app.SetUp("codex"); err == nil || err.Error() != tc.want {
				t.Fatalf("SetUp = %v", err)
			}
			if after := tree(t, installed); !maps.Equal(before, after) {
				t.Fatal("the installed engine changed")
			}
		})
	}
}

// tree maps each file under root to its contents and mode.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		found[path] = info.Mode().String() + " " + string(data)
		return err
	})
	if err != nil || len(found) == 0 {
		t.Fatalf("installed engine: %d files, %v", len(found), err)
	}
	return found
}

func TestSetUpRefusesOtherAgents(t *testing.T) {
	app, _, _ := setupApp(t)
	if _, err := app.SetUp("claude"); err == nil {
		t.Fatal("SetUp(claude) succeeded")
	}
	if _, err := app.Actions("claude"); err == nil {
		t.Fatal("Actions(claude) succeeded")
	}
}

// The notice is decided from the identifier of the record's active helper; a
// record holding the original's signed helper cannot be made here.
func TestHelperNotice(t *testing.T) {
	const notice = "Another notification helper is active on this Mac. Set up replaces it with Agent Chime's for every agent set up there."
	for id, want := range map[string]string{"io.github.k97.agent-chime.notifier": "", "com.example.other.notifier": notice, "": notice} {
		if got := noticeFor(id); got != want {
			t.Errorf("noticeFor(%q) = %q", id, got)
		}
	}
	// The helper's own Info.plist reads as ours; unreadable ones read as "".
	if got := plistID(filepath.Join("..", "swift-notifier", "Resources", "Info.plist")); got != helperID {
		t.Errorf("swift-notifier Info.plist = %q", got)
	}
	dir := t.TempDir()
	for name, data := range map[string]string{"binary": "bplist00\x01\x02", "nokey": `<plist><dict><key>CFBundleName</key><string>x</string></dict></plist>`} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := plistID(path); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := plistID(filepath.Join(dir, "missing")); got != "" {
		t.Errorf("missing: %q", got)
	}
	// No helper in the record: no notice.
	app, _, _ := setupApp(t)
	if got, err := app.Actions("codex"); err != nil || got.Notice != "" {
		t.Fatalf("Actions = %+v, %v", got, err)
	}
	// Setup's warnings and a settings problem both reach the result.
	got := setupResult(setup.Report{Warnings: []string{"w"}, SettingsProblem: "p"})
	if !slices.Equal(got.Warnings, []string{"w", "p"}) {
		t.Fatalf("Warnings = %v", got.Warnings)
	}
}

func TestPlainWarnings(t *testing.T) {
	const pre = "runtime committed; native registration reconciliation incomplete: "
	const clause = `LaunchServices still prefers a different callback reader "/Users/someone/Library/Application Support/agent-notifications/native/generation-abc.app"; explicitly reconcile that registration`
	const raw = pre + clause
	const plain = "Another notification helper is registered on this Mac. Clicking a notification may open it instead of Agent Chime."
	for _, c := range []struct {
		name     string
		in, want []string
	}{
		{"none", nil, nil},
		{"callback reader", []string{raw}, []string{plain}},
		{"callback reader, path with quote", []string{pre + `LaunchServices still prefers a different callback reader "/Users/someone/a\"b.app"; explicitly reconcile that registration`}, []string{plain}},
		{"prefix only", []string{strings.TrimSpace(pre)}, []string{strings.TrimSpace(pre)}},
		{"other failure under the prefix", []string{pre + "register active native bundle: boom"}, []string{pre + "register active native bundle: boom"}},
		{"deferred", []string{pre + "native registration deferred during installation recovery"}, []string{pre + "native registration deferred during installation recovery"}},
		{"other failure with a home path", []string{pre + "unregister obsolete native bundle /Users/someone/x.app: exit 1"}, []string{pre + "unregister obsolete native bundle ~/x.app: exit 1"}},
		{"joined, reader first", []string{pre + "register active native bundle: boom\n" + clause}, []string{"register active native bundle: boom\n" + plain}},
		{"joined, reader last, with a home path", []string{pre + "query preferred native registration: /Users/someone/x failed\n" + clause}, []string{"query preferred native registration: ~/x failed\n" + plain}},
		{"unrelated", []string{"hooks.json was backed up"}, []string{"hooks.json was backed up"}},
		{"unix home", []string{`could not read /Users/someone/.codex/config.toml here`}, []string{`could not read ~/.codex/config.toml here`}},
		{"linux home", []string{`/home/someone/.codex/hooks.json is odd`}, []string{`~/.codex/hooks.json is odd`}},
		{"home with a space", []string{`open "/Users/First Last/Library/x.app"`}, []string{`open "~/Library/x.app"`}},
		{"home without a trailing slash", []string{`bad "/Users/someone" folder`, `bad /Users/someone`}, []string{`bad "~" folder`, `bad ~`}},
		{"space after a bare home keeps the text", []string{`see /Users/someone and /tmp/y`}, []string{`see ~ and /tmp/y`}},
		{"file url", []string{`open file:///Users/someone/Library/x`}, []string{`open ~/Library/x`}},
		{"windows home", []string{`cannot open "C:\Users\someone\.codex\hooks.json"`}, []string{`cannot open "~\.codex\hooks.json"`}},
		{"windows home as %q prints it", []string{`cannot open "C:\\Users\\someone\\.codex\\hooks.json"`}, []string{`cannot open "~\\.codex\\hooks.json"`}},
		{"windows forward slashes", []string{`cannot open C:/Users/someone/.codex/hooks.json`}, []string{`cannot open ~/.codex/hooks.json`}},
		{"windows lowercase", []string{`cannot open c:\users\someone\.codex`}, []string{`cannot open ~\.codex`}},
		{"windows home with a space", []string{`cannot open "C:\Users\First Last\.codex"`}, []string{`cannot open "~\.codex"`}},
		{"other path kept", []string{`see /opt/home/someone/x and /tmp/y`}, []string{`see /opt/home/someone/x and /tmp/y`}},
		{"several", []string{"first", raw, "in /Users/someone/Library/x", "second"}, []string{"first", plain, "in ~/Library/x", "second"}},
	} {
		in := slices.Clone(c.in)
		if got := plainWarnings(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		if !slices.Equal(in, c.in) {
			t.Errorf("%s: input changed to %q", c.name, c.in)
		}
	}
	if strings.Contains(plain, "someone") {
		t.Fatal("plain text leaks a name")
	}
}
