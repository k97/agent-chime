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
	"runtime"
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
	"github.com/777genius/agent-notifications/internal/codexsetup"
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

func TestSendSetupTestUsesTheRecordedRuntime(t *testing.T) {
	testenv.Set(t, t.TempDir())
	control, runtimeRoot := observertest.Gemini(t, "")
	bin := filepath.Join(runtimeRoot, "bin", "claude-notifications")
	if err := os.MkdirAll(filepath.Join(runtimeRoot, "bin", "ClaudeNotifier.app"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	var calls [][]string
	a := &App{controlRoot: control, goos: "darwin", run: func(_ context.Context, b string, env []string, args ...string) (string, error) {
		calls = append(calls, append([]string{b}, args...))
		if !slices.Contains(env, "CLAUDE_PLUGIN_ROOT="+runtimeRoot) {
			t.Errorf("env %q", env)
		}
		if args[len(args)-1] == "--probe" {
			return "agent-chime-engine 1\n", nil
		}
		return "", nil
	}}
	if err := a.SendSetupTest(); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{bin, "test-notification", "--probe"}, {bin, "test-notification", "--agent", "claude", "--status", "task_complete"}}
	if !slices.EqualFunc(calls, want, slices.Equal) {
		t.Fatalf("runs %q", calls)
	}
	// No record: the first ready engine, as Send test.
	a = &App{controlRoot: t.TempDir(), installs: []engine.Install{{Agent: "claude", State: engine.Absent}, {Agent: "codex", State: engine.Absent}}}
	if err := a.SendSetupTest(); err == nil || err.Error() != "No engine found. Send test needs the Agent Chime build: see Preferences." {
		t.Fatalf("err = %v", err)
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
// runner that refuses all but the shared runtime's preparation, so refreshing
// the installs after setup runs no stub. The bundle is the repository's own,
// as AGENT_CHIME_ENGINE_BUNDLE.
func setupApp(t *testing.T) (app *App, codexHome, bundle string) {
	t.Helper()
	root, err := installruntime.CanonicalPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testenv.Set(t, root)
	bundle = setuptest.Bundle(t)
	t.Setenv("AGENT_CHIME_ENGINE_BUNDLE", bundle)
	return &App{controlRoot: filepath.Join(root, "control"), run: setuptest.Prepare(fakeEngine(nil, "agent-chime-engine 1", ""))}, os.Getenv("CODEX_HOME"), bundle
}

// fakeEngine answers the probe and --version with the given lines ("" fails)
// and fails every other run, recording each into calls when it is not nil.
func fakeEngine(calls *[][]string, probe, version string) engine.Runner {
	return func(_ context.Context, bin string, _ []string, args ...string) (string, error) {
		if calls != nil {
			*calls = append(*calls, append([]string{bin}, args...))
		}
		if out := map[string]string{"test-notification --probe": probe, "--version": version}[strings.Join(args, " ")]; out != "" {
			return out + "\n", nil
		}
		return "", errors.New("no engine runs in tests")
	}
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

// onScreen is dir as Actions shows it: under the (temporary) home folder, as ~.
func onScreen(dir string) string { return "~" + strings.TrimPrefix(dir, os.Getenv("HOME")) }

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
		"the original's hooks, no record (its 1.42.0 to 1.43.1)": {func(t *testing.T, _ *App, codexHome, _ string) {
			data, err := codexsetup.RenderHooksJSON(filepath.Join(codexHome, codexsetup.InstallDirName))
			if err == nil {
				err = os.WriteFile(filepath.Join(codexHome, "hooks.json"), data, 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
		}, Actions{Other: true, Reason: otherReason}},
		// The original installed as a Codex plugin: it is left alone, even next to our hooks.
		"plugin enabled, no hooks": {func(t *testing.T, _ *App, codexHome, _ string) { codexrecord.Plugin(t, codexHome, true) }, Actions{Other: true, Reason: otherReason}},
		"plugin enabled and our hooks": {func(t *testing.T, app *App, codexHome, _ string) {
			mustSetUp(t, app)
			codexrecord.Plugin(t, codexHome, true)
		}, Actions{Other: true, Reason: otherReason}},
		// Our setup cut off between publishing hooks.json and writing the record: repair stays open.
		"our hooks, record without Codex, transaction pending": {func(t *testing.T, app *App, codexHome, _ string) {
			app.controlRoot = observertest.OpenCode(t, false)
			data, err := codexsetup.RenderHooksJSON(filepath.Join(codexHome, codexsetup.InstallDirName))
			if err == nil {
				err = errors.Join(os.WriteFile(filepath.Join(codexHome, "hooks.json"), data, 0o600), os.WriteFile(filepath.Join(app.controlRoot, "transaction.json"), []byte("{}"), 0o600))
			}
			if err != nil {
				t.Fatal(err)
			}
		}, Actions{SetUp: "repair", Remove: true}},
	} {
		t.Run(name, func(t *testing.T) {
			app, codexHome, bundle := setupApp(t)
			tc.before(t, app, codexHome, bundle)
			tc.want.Folder, tc.want.Found = onScreen(codexHome), true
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
	if got.Message+" "+got.NextStep != "Codex is set up. Start Codex and trust Agent Chime's hooks when it asks." {
		t.Fatalf("SetUp = %+v", got)
	}
}

func TestRemove(t *testing.T) {
	app, codexHome, _ := setupApp(t)
	mustSetUp(t, app)
	if _, err := app.Remove("codex"); err != nil {
		t.Fatal(err)
	}
	if got, err := app.Actions("codex"); err != nil || got != (Actions{SetUp: "setup", Folder: onScreen(codexHome), Found: true}) {
		t.Fatalf("Actions after Remove = %+v, %v", got, err)
	}
	if _, err := app.Remove("claude"); err == nil {
		t.Fatal("Remove(claude) succeeded")
	}
}

func TestSetUpBlockedByPlugin(t *testing.T) {
	app, codexHome, _ := setupApp(t)
	codexrecord.Plugin(t, codexHome, true)
	if _, err := app.SetUp("codex"); err == nil || err.Error() != otherReason {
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

// Claude Code's command is looked for only when Set up or Remove runs; not
// found, nothing runs and the row says what to do.
func TestClaudeNotFound(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the app sets up Claude Code on macOS only")
	}
	app, _, _ := setupApp(t)
	var calls [][]string
	app.run, app.exists = fakeEngine(&calls, "agent-chime-engine 1", ""), func(string) bool { return false }
	if _, err := app.SetUp("claude"); err == nil || err.Error() != "Claude Code's command was not found. Open Claude Code once from Terminal, then press Set up again." {
		t.Fatalf("SetUp = %v", err)
	}
	ourClaudePlugin(t, "/p")
	if _, err := app.Remove("claude"); err == nil || err.Error() != "Claude Code's command was not found. Open Claude Code once from Terminal, then press Remove again." {
		t.Fatalf("Remove = %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("ran %q", calls)
	}
}

// Claude Code's command gone and our plugin no longer listed: Remove still
// unhooks the engine, and runs no claude command. A failed unhook stops there.
func TestRemoveClaudeWhenClaudeIsGone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the app sets up Claude Code on macOS only")
	}
	app, _, bundle := setupApp(t)
	app.exists = func(string) bool { return false }
	root := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "plugins", "cache", "agent-chime", "claude-notifications-go", "1.0.0")
	setuptest.Record(t, app.controlRoot, filepath.Join(app.controlRoot, "runtime"), map[string]installruntime.Consumer{"claude-hooks": {RuntimeRoot: root}})
	var calls [][]string
	fail := false
	app.run = func(_ context.Context, bin string, _ []string, args ...string) (string, error) {
		calls = append(calls, append([]string{bin}, args...))
		if fail {
			return "", errors.New("the engine failed")
		}
		return "", nil
	}
	fail = true
	if _, err := app.Remove("claude"); err == nil || len(calls) != 1 {
		t.Fatalf("Remove = %v, ran %q", err, calls)
	}
	calls, fail = nil, false
	got, err := app.Remove("claude")
	if err != nil || got.Message != "Agent Chime's setup is removed from Claude Code. Claude Code's plugin was not found." {
		t.Fatalf("Remove = %+v, %v", got, err)
	}
	want := []string{engineBinary(bundle, runtime.GOOS, runtime.GOARCH), "internal-install-runtime", "--remove", "--consumer", "claude-hooks",
		"--target", filepath.Join(root, "bin"), "--control-root", app.controlRoot}
	if len(calls) != 1 || !slices.Equal(calls[0], want) {
		t.Fatalf("ran %q, want %q", calls, want)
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
	got := setupResult("codex", setup.Report{Warnings: []string{"w"}, SettingsProblem: "p"})
	if !slices.Equal(got.Warnings, []string{"w", "p"}) {
		t.Fatalf("Warnings = %v", got.Warnings)
	}
}

func TestPlainWarnings(t *testing.T) {
	const pre = "runtime committed; native registration reconciliation incomplete: "
	const clause = `LaunchServices still prefers a different callback reader "/Users/someone/Library/Application Support/agent-notifications/native/generation-abc.app"; explicitly reconcile that registration`
	const raw = pre + clause
	const plain = "Another copy of Agent Chime's helper is registered, so a click may open that copy."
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

const (
	otherReason   = "Set up by another installation. Agent Chime leaves it as it is."
	windowsReason = "Setting up agents from the app is not available on Windows yet."
	newerReason   = "A newer engine is installed."
)

// helperApp lays out a helper whose Info.plist names id.
func helperApp(t *testing.T, id string) string {
	t.Helper()
	app := filepath.Join(t.TempDir(), "Helper.app")
	plist := `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>` + id + `</string></dict></plist>`
	if err := errors.Join(os.MkdirAll(filepath.Join(app, "Contents"), 0o700), os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o600)); err != nil {
		t.Fatal(err)
	}
	return app
}

// engineFiles lays out empty engine files under one folder and returns their paths.
func engineFiles(t *testing.T) func(rel string) string {
	t.Helper()
	dir := t.TempDir()
	return func(rel string) string {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, nil, 0o700)); err != nil {
			t.Fatal(err)
		}
		return path
	}
}

// Who wrote the shared record is decided once, from the record's helper, else
// from the first consumer's engine answering the probe.
func TestOriginalInstalled(t *testing.T) {
	type consumers = map[string]installruntime.Consumer
	ours, theirs := helperApp(t, helperID), helperApp(t, "com.777genius.agent-notifications")
	missing := filepath.Join(t.TempDir(), "Gone.app")
	const eng = "claude-notifications-darwin-arm64"
	exe := engineFiles(t)
	rt, o, g := exe("rt/bin/e"), exe("o"), exe("g")
	root := func(rel string) string { return filepath.Dir(filepath.Dir(exe(rel + "/bin/" + eng))) }
	cx, prep, c200, c151 := root("cx"), root("c/runtime"), root("cache/2.0.0"), root("cache/1.51.6")
	opencode := consumers{"opencode-notifications": {Commands: []string{rt, "opencode-event"}}}
	for _, tc := range []struct {
		name   string
		l      installruntime.Ledger
		probe  string // "" fails as an engine without the probe does
		want   bool
		probed []string
	}{
		{"no record", installruntime.Ledger{}, "", false, nil},
		{"record with no consumers", installruntime.Ledger{RuntimeRoot: "/rt", Native: &installruntime.NativeRecord{Path: theirs}}, "", false, nil},
		{"helper ours", installruntime.Ledger{Consumers: opencode, Native: &installruntime.NativeRecord{Path: ours}}, "", false, nil},
		{"helper the original's", installruntime.Ledger{Consumers: opencode, Native: &installruntime.NativeRecord{Path: theirs}}, "agent-chime-engine 1", true, nil},
		{"helper plist unreadable, probe ours", installruntime.Ledger{Consumers: opencode, Native: &installruntime.NativeRecord{Path: missing}}, "agent-chime-engine 1", false, []string{rt}},
		{"helper plist unreadable, probe fails", installruntime.Ledger{Consumers: opencode, Native: &installruntime.NativeRecord{Path: missing}}, "", true, []string{rt}},
		{"no helper, probe ours", installruntime.Ledger{Consumers: opencode}, "agent-chime-engine 1", false, []string{rt}},
		{"no helper, probe unknown command", installruntime.Ledger{Consumers: opencode}, "", true, []string{rt}},
		{"no helper, probe answers something else", installruntime.Ledger{Consumers: opencode}, "agent-chime-engine 2", true, []string{rt}},
		{"no helper, Codex probed under its runtime root", installruntime.Ledger{RuntimeRoot: "/other",
			Consumers: consumers{"codex:/h/hooks.json": {RuntimeRoot: cx, Commands: []string{"sh -c x"}}}}, "agent-chime-engine 1", false,
			[]string{filepath.Join(cx, "bin", eng)}},
		{"no helper, first consumer by name", installruntime.Ledger{Consumers: consumers{
			"sibling": {Registration: "accepted-peer"}, "opencode-notifications": {Commands: []string{o}}, "gemini-notifications": {Commands: []string{g}}}},
			"agent-chime-engine 1", false, []string{g}},
		// Only the Codex, OpenCode and Gemini CLI engines are ever run: other commands are not ours to run.
		// Agent Chime never writes other consumers, and its desktop records carry its helper: fail safe.
		{"no helper, no agent engine recorded", installruntime.Ledger{Consumers: consumers{"sibling": {Registration: "accepted-peer"}, "x": {Commands: []string{"/x"}}}}, "agent-chime-engine 1", true, nil},
		{"no helper, only Pi", installruntime.Ledger{Consumers: consumers{"pi-notifications": {Commands: []string{"/p"}}}}, "agent-chime-engine 1", true, nil},
		{"no helper, only Qoder", installruntime.Ledger{Consumers: consumers{"qoder-notifications": {Commands: []string{"/q"}}}}, "agent-chime-engine 1", true, nil},
		{"helper unreadable, only Qoder", installruntime.Ledger{Consumers: consumers{"qoder-notifications": {Commands: []string{"/q"}}}, Native: &installruntime.NativeRecord{Path: missing}}, "agent-chime-engine 1", true, nil},
		{"no helper, only an MCP client's command", installruntime.Ledger{Consumers: consumers{"agentnotify-mcp:x": {Commands: []string{"/bin/rm", "-rf", "/"}}}}, "agent-chime-engine 1", true, nil},
		{"no helper, an MCP client's command before OpenCode", installruntime.Ledger{Consumers: consumers{"agentnotify-mcp:x": {Commands: []string{"/bin/rm", "-rf", "/"}},
			"opencode-notifications": {Commands: []string{o}}}}, "", true, []string{o}},
		{"no helper, agent engine recorded with a relative path", installruntime.Ledger{Consumers: consumers{"gemini-notifications": {Commands: []string{"relative"}}}}, "agent-chime-engine 1", true, nil},
		// Claude Code's consumer and the runtime prepared before it: the engine under their runtime root.
		{"helper plist unreadable, only the runtime preparation, probe ours", installruntime.Ledger{Native: &installruntime.NativeRecord{Path: missing},
			Consumers: consumers{"agent-chime-runtime-preparation": {RuntimeRoot: prep}}}, "agent-chime-engine 1", false,
			[]string{filepath.Join(prep, "bin", eng)}},
		{"no helper, only Claude Code, probe ours", installruntime.Ledger{Consumers: consumers{"claude-hooks": {RuntimeRoot: c200}}}, "agent-chime-engine 1", false,
			[]string{filepath.Join(c200, "bin", eng)}},
		{"no helper, only Claude Code, probe unknown command", installruntime.Ledger{Consumers: consumers{"claude-hooks": {RuntimeRoot: c151}}}, "", true,
			[]string{filepath.Join(c151, "bin", eng)}},
		{"no helper, only Claude Code with no runtime root", installruntime.Ledger{Consumers: consumers{"claude-hooks": {Commands: []string{"/x"}}}}, "agent-chime-engine 1", true, nil},
	} {
		var calls [][]string
		got := originalInstalled(tc.l, "darwin", "arm64", fakeEngine(&calls, tc.probe, ""))
		var probed []string
		for _, c := range calls {
			if !slices.Equal(c[1:], []string{"test-notification", "--probe"}) {
				t.Errorf("%s: ran %q", tc.name, c)
			}
			probed = append(probed, c[0])
		}
		if got != tc.want || !slices.Equal(probed, tc.probed) {
			t.Errorf("%s: original %v, probed %q; want %v, %q", tc.name, got, probed, tc.want, tc.probed)
		}
	}
	// Stable engines decide first; Claude Code's (Claude may delete its folder)
	// and the leftover preparation's come last. An engine file that is gone is
	// skipped; with none left, the record stays the original's.
	gone := filepath.Join(t.TempDir(), "gone")
	for _, tc := range []struct {
		name   string
		l      installruntime.Ledger
		probes map[string]string // what each engine prints for the probe
		want   bool
		probed []string
	}{
		{"Claude Code's engine gone, OpenCode ours", installruntime.Ledger{Consumers: consumers{"claude-hooks": {RuntimeRoot: gone}, "opencode-notifications": {Commands: []string{o}}}},
			map[string]string{o: "agent-chime-engine 1"}, false, []string{o}},
		{"Codex engine gone, Gemini CLI ours", installruntime.Ledger{Consumers: consumers{"codex:/h/hooks.json": {RuntimeRoot: gone}, "gemini-notifications": {Commands: []string{g}}}},
			map[string]string{g: "agent-chime-engine 1"}, false, []string{g}},
		{"Claude Code's engine gone, preparation ours", installruntime.Ledger{Consumers: consumers{"claude-hooks": {RuntimeRoot: gone}, "agent-chime-runtime-preparation": {RuntimeRoot: prep}}},
			map[string]string{filepath.Join(prep, "bin", eng): "agent-chime-engine 1"}, false, []string{filepath.Join(prep, "bin", eng)}},
		{"preparation ours, OpenCode the original's", installruntime.Ledger{Consumers: consumers{"agent-chime-runtime-preparation": {RuntimeRoot: prep}, "opencode-notifications": {Commands: []string{o}}}},
			map[string]string{filepath.Join(prep, "bin", eng): "agent-chime-engine 1", o: "hello"}, true, []string{o}},
		{"Claude Code ours, Gemini CLI the original's", installruntime.Ledger{Consumers: consumers{"claude-hooks": {RuntimeRoot: c200}, "gemini-notifications": {Commands: []string{g}}}},
			map[string]string{filepath.Join(c200, "bin", eng): "agent-chime-engine 1", g: "hello"}, true, []string{g}},
		{"every engine gone", installruntime.Ledger{Consumers: consumers{"claude-hooks": {RuntimeRoot: gone}, "opencode-notifications": {Commands: []string{filepath.Join(gone, "e")}}}},
			map[string]string{}, true, nil},
	} {
		var probed []string
		run := func(_ context.Context, bin string, _ []string, args ...string) (string, error) {
			probed = append(probed, bin)
			if out, ok := tc.probes[bin]; ok && slices.Equal(args, []string{"test-notification", "--probe"}) {
				return out + "\n", nil
			}
			return "", errors.New("unknown command")
		}
		if got := originalInstalled(tc.l, "darwin", "arm64", run); got != tc.want || !slices.Equal(probed, tc.probed) {
			t.Errorf("%s: original %v, probed %q; want %v, %q", tc.name, got, probed, tc.want, tc.probed)
		}
	}
}

// openCodeGemini isolates the folders OpenCode and Gemini CLI are looked for in.
func openCodeGemini(t *testing.T) (opencode, gemini string) {
	t.Helper()
	t.Setenv("OPENCODE_CONFIG_DIR", "")
	t.Setenv("GEMINI_CLI_HOME", "")
	return filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "opencode"), filepath.Join(os.Getenv("HOME"), ".gemini")
}

func wantActions(t *testing.T, app *App, agent string, want Actions) {
	t.Helper()
	want.Folder = onScreen(want.Folder)
	if got, err := app.Actions(agent); err != nil || got != want {
		t.Fatalf("Actions(%s) = %+v, %v\nwant %+v", agent, got, err, want)
	}
}

// ~/.gemini/config only holds the shared hook file: agy's own folder is ~/.gemini/antigravity-cli.
func TestActionsAntigravityFolder(t *testing.T) {
	app, _, _ := setupApp(t)
	home := os.Getenv("HOME")
	if err := os.MkdirAll(filepath.Join(home, ".gemini", "config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".gemini", "config", "hooks.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(home, ".gemini", "antigravity-cli")
	wantActions(t, app, "antigravity", Actions{SetUp: "setup", Folder: folder})
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	wantActions(t, app, "antigravity", Actions{SetUp: "setup", Folder: folder, Found: true})
}

func TestActionsOpenCodeGemini(t *testing.T) {
	app, codexHome, _ := setupApp(t)
	opencode, gemini := openCodeGemini(t)
	wantActions(t, app, "opencode", Actions{SetUp: "setup", Folder: opencode})
	wantActions(t, app, "gemini", Actions{SetUp: "setup", Folder: gemini})
	if err := errors.Join(os.MkdirAll(opencode, 0o700), os.MkdirAll(gemini, 0o700)); err != nil {
		t.Fatal(err)
	}
	// Recorded with Agent Chime's engine (webhook-only, so decided by the probe).
	app.controlRoot = observertest.OpenCode(t, false)
	wantActions(t, app, "opencode", Actions{SetUp: "repair", Remove: true, Folder: opencode, Found: true})
	wantActions(t, app, "gemini", Actions{SetUp: "setup", Folder: gemini, Found: true})
	geminiEngine := engineFiles(t)("engine") // a recorded engine that is gone is skipped
	app.controlRoot, _ = observertest.Gemini(t, "", geminiEngine, "gemini-event")
	wantActions(t, app, "gemini", Actions{SetUp: "repair", Remove: true, Folder: gemini, Found: true})
	// A newer engine under the recorded runtime is never replaced.
	var calls [][]string
	app.run = fakeEngine(&calls, "agent-chime-engine 1", "claude-notifications v99.0.0")
	wantActions(t, app, "gemini", Actions{Remove: true, Reason: newerReason, Folder: gemini, Found: true})
	if !slices.ContainsFunc(calls, func(c []string) bool { return slices.Equal(c, []string{geminiEngine, "--version"}) }) {
		t.Fatalf("the recorded engine was not asked: %q", calls)
	}
	app.run = fakeEngine(nil, "agent-chime-engine 1", "claude-notifications v0.0.1")
	wantActions(t, app, "gemini", Actions{SetUp: "repair", Remove: true, Folder: gemini, Found: true})
	// The original's record: every agent is left as it is.
	app.run = fakeEngine(nil, "", "")
	wantActions(t, app, "codex", Actions{Other: true, Reason: otherReason, Folder: codexHome, Found: true})
	wantActions(t, app, "opencode", Actions{Other: true, Reason: otherReason, Folder: opencode, Found: true})
	wantActions(t, app, "gemini", Actions{Other: true, Reason: otherReason, Folder: gemini, Found: true})
}

// The original's Codex hooks from releases that wrote no record (1.42.0 to
// 1.43.1), or its Claude Code plugin, mean the original is installed. Decided
// from files alone: no engine runs.
func TestActionsOriginalFromFiles(t *testing.T) {
	hooks := func(t *testing.T, _ *App, codexHome string) {
		t.Helper()
		data, err := codexsetup.RenderHooksJSON(filepath.Join(codexHome, codexsetup.InstallDirName))
		if err == nil {
			err = os.WriteFile(filepath.Join(codexHome, "hooks.json"), data, 0o600)
		}
		if err != nil || !codexsetup.HasManagedHooks(codexHome) {
			t.Fatalf("staging the original's hooks: %v", err)
		}
	}
	plugins := func(data string) func(*testing.T, *App, string) {
		return func(t *testing.T, _ *App, _ string) {
			t.Helper()
			dir := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "plugins")
			if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(filepath.Join(dir, "installed_plugins.json"), []byte(data), 0o600)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, tc := range map[string]struct {
		before func(t *testing.T, app *App, codexHome string)
		other  bool
	}{
		"Codex hooks, no record": {hooks, true},
		"Codex hooks, a record without Codex (Agent Chime's OpenCode)": {func(t *testing.T, app *App, codexHome string) {
			hooks(t, app, codexHome)
			app.controlRoot = observertest.OpenCode(t, false)
		}, true},
		"Codex plugin enabled": {func(t *testing.T, _ *App, codexHome string) { codexrecord.Plugin(t, codexHome, true) }, true},
		"Codex hooks, record unreadable": {func(t *testing.T, app *App, codexHome string) {
			hooks(t, app, codexHome)
			if err := errors.Join(os.MkdirAll(app.controlRoot, 0o700), os.WriteFile(filepath.Join(app.controlRoot, "ownership.json"), []byte("{"), 0o600)); err != nil {
				t.Fatal(err)
			}
		}, false},
		"Claude Code plugin":                        {plugins(`{"version":2,"plugins":{"claude-notifications-go@claude-notifications-go":[{"scope":"user","installPath":"/p"}]}}`), true},
		"Claude Code plugin, another marketplace":   {plugins(`{"plugins":{"claude-notifications-go@someone-else":[{"scope":"project","installPath":"/p"}]}}`), true},
		"Claude Code plugin listed with no install": {plugins(`{"plugins":{"claude-notifications-go@claude-notifications-go":[]}}`), false},
		"our Claude Code plugin":                    {plugins(`{"plugins":{"claude-notifications-go@agent-chime":[{"scope":"user","installPath":"/p"}]}}`), false},
		"ours, and the original's installed after":  {plugins(`{"plugins":{"claude-notifications-go@agent-chime":[{"scope":"user","installPath":"/p"}],"claude-notifications-go@claude-notifications-go":[{"scope":"user","installPath":"/q"}]}}`), true},
		"another Claude Code plugin":                {plugins(`{"plugins":{"claude-notifications-go-extra@m":[{"scope":"user"}],"other@claude-notifications-go":[{"scope":"user"}]}}`), false},
		"plugin list malformed":                     {plugins(`{"plugins":`), false},
		"plugin list unreadable": {func(t *testing.T, _ *App, _ string) {
			if err := os.MkdirAll(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "plugins", "installed_plugins.json"), 0o700); err != nil {
				t.Fatal(err)
			}
		}, false},
		"nothing": {func(*testing.T, *App, string) {}, false},
	} {
		t.Run(name, func(t *testing.T) {
			app, codexHome, _ := setupApp(t)
			opencode, gemini := openCodeGemini(t)
			var calls [][]string
			app.run = fakeEngine(&calls, "agent-chime-engine 1", "")
			tc.before(t, app, codexHome)
			if !tc.other {
				if got, err := app.Actions("codex"); err != nil || got.Other || got.SetUp == "" {
					t.Fatalf("Actions(codex) = %+v, %v", got, err)
				}
				return
			}
			for agent, dir := range map[string]string{"codex": codexHome, "opencode": opencode, "gemini": gemini} {
				wantActions(t, app, agent, Actions{Other: true, Reason: otherReason, Folder: dir, Found: isDir(dir)})
				_, setUpErr := app.SetUp(agent)
				_, removeErr := app.Remove(agent)
				if setUpErr == nil || setUpErr.Error() != otherReason || removeErr == nil || removeErr.Error() != otherReason {
					t.Errorf("%s: SetUp = %v, Remove = %v", agent, setUpErr, removeErr)
				}
			}
			if len(calls) != 0 {
				t.Fatalf("ran %q", calls)
			}
		})
	}
}

// The screen shows the folder under the user's home as ~, any other as it is;
// setup still gets the real folder (mustSetUp in TestActions).
func TestActionsFolderShowsHome(t *testing.T) {
	app, _, _ := setupApp(t)
	openCodeGemini(t)
	for codexHome, want := range map[string]string{
		filepath.Join(os.Getenv("HOME"), ".codex"): filepath.Join("~", ".codex"),
		os.Getenv("HOME") + "-other":               os.Getenv("HOME") + "-other",
		filepath.Join(t.TempDir(), "codex"):        "",
	} {
		t.Setenv("CODEX_HOME", codexHome)
		if want == "" {
			want = codexHome
		}
		if got, err := app.Actions("codex"); err != nil || got.Folder != want {
			t.Errorf("CODEX_HOME %s: Folder %q, %v; want %q", codexHome, got.Folder, err, want)
		}
	}
	if got, _ := app.Actions("gemini"); got.Folder != filepath.Join("~", ".gemini") {
		t.Errorf("gemini Folder %q", got.Folder)
	}
}

func TestActionsUnknownAgent(t *testing.T) {
	app, _, _ := setupApp(t)
	for _, agent := range []string{"", "pi", "qoder", "cursor", "OpenCode", "Claude Code"} {
		if _, err := app.Actions(agent); err == nil {
			t.Errorf("Actions(%q) succeeded", agent)
		}
		if _, err := app.SetUp(agent); err == nil {
			t.Errorf("SetUp(%q) succeeded", agent)
		}
		if _, err := app.Remove(agent); err == nil {
			t.Errorf("Remove(%q) succeeded", agent)
		}
	}
}

func TestNoBundleReason(t *testing.T) {
	app, codexHome, _ := setupApp(t)
	opencode, gemini := openCodeGemini(t)
	t.Setenv("AGENT_CHIME_ENGINE_BUNDLE", filepath.Join(t.TempDir(), "missing"))
	for agent, dir := range map[string]string{"codex": codexHome, "opencode": opencode, "gemini": gemini, "claude": os.Getenv("CLAUDE_CONFIG_DIR")} {
		wantActions(t, app, agent, Actions{Reason: noBundleText, Folder: dir, Found: isDir(dir)})
		if _, err := app.SetUp(agent); err == nil || err.Error() != noBundleText {
			t.Errorf("SetUp(%s) = %v", agent, err)
		}
	}
}

func TestActionsWindows(t *testing.T) {
	app, codexHome, _ := setupApp(t)
	opencode, gemini := openCodeGemini(t)
	var calls [][]string
	app.goos, app.run = "windows", fakeEngine(&calls, "agent-chime-engine 1", "")
	for agent, dir := range map[string]string{"codex": codexHome, "opencode": opencode, "gemini": gemini, "claude": os.Getenv("CLAUDE_CONFIG_DIR")} {
		wantActions(t, app, agent, Actions{Reason: windowsReason, Folder: dir, Found: isDir(dir)})
		_, setUpErr := app.SetUp(agent)
		_, removeErr := app.Remove(agent)
		for _, err := range []error{setUpErr, removeErr} {
			if err == nil || err.Error() != windowsReason {
				t.Errorf("%s: %v", agent, err)
			}
		}
	}
	if len(calls) != 0 {
		t.Fatalf("ran %q", calls)
	}
}

// engineRuns answers the probe as Agent Chime's engine, fails --version, and
// lets every other run succeed unless failure names its command.
func engineRuns(calls *[][]string, failure map[string]string) engine.Runner {
	return func(_ context.Context, bin string, _ []string, args ...string) (string, error) {
		*calls = append(*calls, append([]string{bin}, args...))
		switch {
		case args[0] == "test-notification":
			return "agent-chime-engine 1\n", nil
		case args[0] == "--version":
			return "", errors.New("no such file")
		case failure[args[0]] != "":
			return failure[args[0]], errors.New("exit status 1")
		}
		return "", nil
	}
}

// runsOf keeps the runs of one engine command.
func runsOf(calls [][]string, command string) (found [][]string) {
	for _, c := range calls {
		if c[1] == command {
			found = append(found, c)
		}
	}
	return found
}

// An agent with no case of its own is an error, never OpenCode's setup.
func TestEngineSetupUnknownAgentErrors(t *testing.T) {
	for _, agent := range []string{"", "codex", "claude", "cursor", "nope"} {
		if _, _, err := engineSetup(agent); err == nil || !strings.Contains(err.Error(), "unsupported agent") {
			t.Errorf("engineSetup(%q) = %v", agent, err)
		}
	}
	for _, agent := range []string{"opencode", "gemini", "antigravity"} {
		if i, r, err := engineSetup(agent); err != nil || i == nil || r == nil {
			t.Errorf("engineSetup(%q) = %v", agent, err)
		}
	}
}

func TestSetUpAndRemoveAntigravity(t *testing.T) {
	app, _, bundle := setupApp(t)
	var calls [][]string
	app.run = engineRuns(&calls, nil)
	bin := filepath.Join(bundle, "bin", "claude-notifications-"+runtime.GOOS+"-"+runtime.GOARCH)
	got, err := app.SetUp("antigravity")
	if err != nil || got.Message != "Antigravity is set up." || got.NextStep != "Restart Antigravity." {
		t.Fatalf("SetUp = %+v, %v", got, err)
	}
	if runs := runsOf(calls, "setup-antigravity"); len(runs) != 1 || runs[0][0] != bin || slices.Contains(runs[0], "--gemini-home") {
		t.Fatalf("runs %q", runs)
	}
}

func TestRemoveAntigravity(t *testing.T) {
	app, _, bundle := setupApp(t)
	var calls [][]string
	app.run = engineRuns(&calls, nil)
	bin := filepath.Join(bundle, "bin", "claude-notifications-"+runtime.GOOS+"-"+runtime.GOARCH)
	// Remove runs only for an agent in the record.
	if _, err := app.Remove("antigravity"); err == nil || len(runsOf(calls, "setup-antigravity")) != 0 {
		t.Fatalf("Remove not in the record = %v, runs %q", err, calls)
	}
	app.controlRoot, _ = observertest.Antigravity(t, "", engineFiles(t)("engine"), "antigravity-event") // a recorded engine that is gone is skipped
	calls = nil
	got, err := app.Remove("antigravity")
	if err != nil || got.Message != "Agent Chime's setup is removed from Antigravity." {
		t.Fatalf("Remove = %+v, %v", got, err)
	}
	if runs := runsOf(calls, "setup-antigravity"); !slices.EqualFunc(runs, [][]string{{bin, "setup-antigravity", "remove", "--control-root", app.controlRoot}}, slices.Equal) {
		t.Fatalf("runs %q", runs)
	}
}

func TestRemoveAntigravityShowsNotice(t *testing.T) {
	app, _, _ := setupApp(t)
	var calls [][]string
	base := engineRuns(&calls, nil)
	app.run = func(ctx context.Context, bin string, env []string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "setup-antigravity" {
			return "setup-antigravity: /Users/someone/.gemini/config/hooks.json has an \"agent-chime\" entry that was changed after Agent Chime wrote it; it was left in place. Remove it yourself if you no longer want it.\nAntigravity notifications remove complete\n", nil
		}
		return base(ctx, bin, env, args...)
	}
	app.controlRoot, _ = observertest.Antigravity(t, "", engineFiles(t)("engine"), "antigravity-event")
	got, err := app.Remove("antigravity")
	if err != nil || got.Message != "Agent Chime's setup is removed from Antigravity." || len(got.Warnings) != 1 ||
		!strings.Contains(got.Warnings[0], "left in place") || !strings.Contains(got.Warnings[0], "~/.gemini/config/hooks.json") {
		t.Fatalf("Remove = %+v, %v", got, err)
	}
}

func TestSetUpAndRemoveOpenCodeGemini(t *testing.T) {
	app, _, bundle := setupApp(t)
	openCodeGemini(t)
	var calls [][]string
	app.run = engineRuns(&calls, nil)
	bin := filepath.Join(bundle, "bin", "claude-notifications-"+runtime.GOOS+"-"+runtime.GOARCH)
	// Nothing recorded yet: the runtime root is named.
	got, err := app.SetUp("opencode")
	if err != nil || got.Message != "OpenCode is set up." || got.NextStep != "Restart OpenCode." {
		t.Fatalf("SetUp = %+v, %v", got, err)
	}
	runs := runsOf(calls, "setup-opencode")
	if len(runs) != 1 || runs[0][0] != bin || !slices.Contains(runs[0], "--runtime-root") ||
		!slices.Contains(runs[0], filepath.Join(app.controlRoot, "runtime")) || !slices.Contains(runs[0], app.controlRoot) {
		t.Fatalf("runs %q", runs)
	}
	if len(runsOf(calls, "config")) != 1 {
		t.Fatalf("config init not run: %q", calls)
	}
	// A recorded runtime root is never named again.
	app.controlRoot, calls = observertest.OpenCode(t, false), nil
	got, err = app.SetUp("gemini")
	if err != nil || got.Message != "Gemini CLI is set up." || got.NextStep != "Restart Gemini CLI." {
		t.Fatalf("SetUp = %+v, %v", got, err)
	}
	if runs = runsOf(calls, "setup-gemini"); len(runs) != 1 || slices.Contains(runs[0], "--runtime-root") {
		t.Fatalf("runs %q", runs)
	}
	// Remove runs only for an agent in the record.
	calls = nil
	if got, err = app.Remove("opencode"); err != nil || got.Message != "Agent Chime's setup is removed from OpenCode." {
		t.Fatalf("Remove = %+v, %v", got, err)
	}
	if runs = runsOf(calls, "setup-opencode"); !slices.EqualFunc(runs, [][]string{{bin, "setup-opencode", "remove", "--control-root", app.controlRoot}}, slices.Equal) {
		t.Fatalf("runs %q", runs)
	}
	if _, err = app.Remove("gemini"); err == nil || len(runsOf(calls, "setup-gemini")) != 0 {
		t.Fatalf("Remove(gemini) not in the record = %v, runs %q", err, calls)
	}
	// An engine failure is its own last line, with no home folder.
	app.run = engineRuns(&calls, map[string]string{"setup-gemini": "setup-gemini: cannot write /Users/someone/.gemini/settings.json\n"})
	if _, err = app.SetUp("gemini"); err == nil || err.Error() != "cannot write ~/.gemini/settings.json" {
		t.Fatalf("SetUp = %v", err)
	}
	// The original's record: nothing runs but the probe.
	calls, app.run = nil, fakeEngine(&calls, "", "")
	_, setUpErr := app.SetUp("opencode")
	_, removeErr := app.Remove("opencode")
	if setUpErr == nil || setUpErr.Error() != otherReason || removeErr == nil || removeErr.Error() != otherReason {
		t.Fatalf("SetUp = %v, Remove = %v", setUpErr, removeErr)
	}
	for _, c := range calls {
		if c[1] != "test-notification" {
			t.Fatalf("ran %q", c)
		}
	}
}

// The guard asks the engine where the record keeps it: the OpenCode or Gemini
// CLI consumer's own binary, else the runtime root as OpenCode and Gemini CLI
// lay it out, else as Codex does (bin/).
func TestNewerRecorded(t *testing.T) {
	const name = "claude-notifications-darwin-arm64"
	bundle := t.TempDir()
	if err := errors.Join(os.MkdirAll(filepath.Join(bundle, ".claude-plugin"), 0o700),
		os.WriteFile(filepath.Join(bundle, ".claude-plugin", "plugin.json"), []byte(`{"version":"2.0.0"}`), 0o600)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		l       installruntime.Ledger
		answers string // the binary that answers --version
		want    bool
		asked   []string
	}{
		{"no runtime recorded", installruntime.Ledger{}, "", false, nil},
		{"runtime made by OpenCode", installruntime.Ledger{RuntimeRoot: "/c/runtime", Consumers: map[string]installruntime.Consumer{
			"opencode-notifications": {Commands: []string{"/c/runtime/" + name, "opencode-event"}}}}, "/c/runtime/" + name, true, []string{"/c/runtime/" + name}},
		{"runtime made by Gemini CLI, then Codex", installruntime.Ledger{RuntimeRoot: "/c/runtime", Consumers: map[string]installruntime.Consumer{
			"codex:/h/hooks.json":  {RuntimeRoot: "/cx", Commands: []string{"sh -c x"}},
			"gemini-notifications": {Commands: []string{"/c/runtime/" + name, "gemini-event"}}}}, "/c/runtime/" + name, true, []string{"/c/runtime/" + name}},
		{"runtime made by OpenCode, its consumer gone", installruntime.Ledger{RuntimeRoot: "/c/runtime", Consumers: map[string]installruntime.Consumer{
			"codex:/h/hooks.json": {RuntimeRoot: "/cx"}}}, filepath.Join("/c/runtime", name), true, []string{filepath.Join("/c/runtime", name)}},
		{"runtime made by Codex", installruntime.Ledger{RuntimeRoot: "/cx", Consumers: map[string]installruntime.Consumer{
			"codex:/h/hooks.json": {RuntimeRoot: "/cx"}}}, filepath.Join("/cx", "bin", name), true, []string{filepath.Join("/cx", name), filepath.Join("/cx", "bin", name)}},
		{"recorded engine cannot be asked", installruntime.Ledger{RuntimeRoot: "/cx"}, "", false, []string{filepath.Join("/cx", name), filepath.Join("/cx", "bin", name)}},
	} {
		var asked []string
		run := func(_ context.Context, bin string, _ []string, args ...string) (string, error) {
			if !slices.Equal(args, []string{"--version"}) {
				t.Errorf("%s: ran %q", tc.name, args)
			}
			asked = append(asked, bin)
			if bin != tc.answers {
				return "", errors.New("no such file")
			}
			return "claude-notifications v99.0.0\n", nil
		}
		if got := newerRecorded(tc.l, "opencode-notifications", bundle, "darwin", "arm64", run); got != tc.want || !slices.Equal(asked, tc.asked) {
			t.Errorf("%s: newer %v, asked %q; want %v, %q", tc.name, got, asked, tc.want, tc.asked)
		}
	}
	// Claude Code's row asks its own engine only, never the record's root's.
	ours := filepath.Join("/cache/2.0.0", "bin", name)
	shared := installruntime.Ledger{RuntimeRoot: "/c/runtime", Consumers: map[string]installruntime.Consumer{
		"claude-hooks": {RuntimeRoot: "/cache/2.0.0"}, "opencode-notifications": {Commands: []string{"/c/runtime/" + name, "opencode-event"}}}}
	for _, tc := range []struct {
		name     string
		l        installruntime.Ledger
		versions map[string]string // what each binary answers to --version
		want     bool
		asked    []string
	}{
		{"its engine newer", shared, map[string]string{ours: "v99.0.0", "/c/runtime/" + name: "v0.0.1"}, true, []string{ours}},
		{"only the root's engine newer", shared, map[string]string{ours: "v0.0.1", "/c/runtime/" + name: "v99.0.0"}, false, []string{ours}},
		{"no Claude Code consumer", installruntime.Ledger{RuntimeRoot: "/c/runtime"}, map[string]string{filepath.Join("/c/runtime", "bin", name): "v99.0.0"}, false, nil},
		{"Claude Code consumer with a relative root", installruntime.Ledger{Consumers: map[string]installruntime.Consumer{"claude-hooks": {RuntimeRoot: "rel"}}}, nil, false, nil},
	} {
		var asked []string
		run := func(_ context.Context, bin string, _ []string, args ...string) (string, error) {
			asked = append(asked, bin)
			if v, ok := tc.versions[bin]; ok && slices.Equal(args, []string{"--version"}) {
				return "claude-notifications " + v + "\n", nil
			}
			return "", errors.New("no such file")
		}
		if got := newerRecorded(tc.l, "claude-hooks", bundle, "darwin", "arm64", run); got != tc.want || !slices.Equal(asked, tc.asked) {
			t.Errorf("Claude Code, %s: newer %v, asked %q; want %v, %q", tc.name, got, asked, tc.want, tc.asked)
		}
	}
}

// ourClaudePlugin lists Agent Chime's Claude Code plugin at path, enabled, next
// to any other plugins given as key and path.
func ourClaudePlugin(t *testing.T, path string, others ...string) {
	t.Helper()
	plugins, enabled := map[string]any{"claude-notifications-go@agent-chime": []map[string]string{{"scope": "user", "installPath": path}}}, map[string]bool{"claude-notifications-go@agent-chime": true}
	for i := 0; i+1 < len(others); i += 2 {
		plugins[others[i]], enabled[others[i]] = []map[string]string{{"scope": "user", "installPath": others[i+1]}}, true
	}
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	for name, v := range map[string]any{"plugins/installed_plugins.json": map[string]any{"version": 2, "plugins": plugins}, "settings.json": map[string]any{"enabledPlugins": enabled}} {
		data, err := json.Marshal(v)
		if err == nil {
			err = errors.Join(os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700), os.WriteFile(filepath.Join(dir, name), data, 0o600))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// claudeApp is setupApp with a claude command found at the returned path; its
// runner acts as claude and the engines: plugin install lists the plugin at
// plugin, the engines commit to the record and lay out their engine files as
// the real ones would, and every engine answers the probe as Agent Chime's.
func claudeApp(t *testing.T, calls *[][]string) (app *App, claude, plugin string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the app sets up Claude Code on macOS only")
	}
	app, _, bundle := setupApp(t)
	claude = filepath.Join(t.TempDir(), "claude")
	t.Setenv("PATH", filepath.Dir(claude))
	plugin = filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "plugins", "cache", "agent-chime", "claude-notifications-go", config.ConsumerVersion)
	app.exists = func(p string) bool { return p == claude }
	eng := engineName(runtime.GOOS, runtime.GOARCH)
	commit := func(change func(l *installruntime.Ledger), engine string) {
		l, _, err := installruntime.ReadOwnership(app.controlRoot)
		if err != nil {
			t.Fatal(err)
		}
		change(&l)
		setuptest.Record(t, app.controlRoot, l.RuntimeRoot, l.Consumers)
		if engine != "" {
			if err := errors.Join(os.MkdirAll(filepath.Dir(engine), 0o700), os.WriteFile(engine, nil, 0o700)); err != nil {
				t.Fatal(err)
			}
		}
	}
	runtimeRoot := filepath.Join(app.controlRoot, "runtime")
	app.run = func(_ context.Context, bin string, _ []string, args ...string) (string, error) {
		*calls = append(*calls, append([]string{bin}, args...))
		switch line := strings.Join(args, " "); {
		case args[0] == "internal-install-runtime" && slices.Contains(args, "--remove"):
			commit(func(l *installruntime.Ledger) {
				delete(l.Consumers, args[slices.Index(args, "--consumer")+1])
				if len(l.Consumers) == 0 && l.RuntimeRoot == plugin { // the engine forgets Claude's cache as the root
					l.RuntimeRoot = ""
				}
			}, "")
		case args[0] == "internal-install-runtime" && slices.Contains(args, setup.PreparationConsumerID):
			commit(func(l *installruntime.Ledger) {
				l.RuntimeRoot, l.Consumers[setup.PreparationConsumerID] = runtimeRoot, installruntime.Consumer{RuntimeRoot: runtimeRoot}
			}, filepath.Join(runtimeRoot, "bin", eng))
		case args[0] == "internal-install-runtime" && slices.Contains(args, "--relocate-versioned-cache"):
			commit(func(l *installruntime.Ledger) {
				l.Consumers["claude-hooks"] = installruntime.Consumer{RuntimeRoot: plugin}
			}, filepath.Join(plugin, "bin", eng))
		case (args[0] == "setup-gemini" || args[0] == "setup-antigravity") && args[1] == "install":
			commit(func(l *installruntime.Ledger) {
				agent := strings.TrimPrefix(args[0], "setup-")
				l.Consumers[agent+"-notifications"] = installruntime.Consumer{Commands: []string{filepath.Join(l.RuntimeRoot, eng), agent + "-event"}}
			}, filepath.Join(runtimeRoot, eng))
		case line == "plugin install claude-notifications-go@agent-chime":
			ourClaudePlugin(t, plugin)
			data, err := os.ReadFile(filepath.Join(bundle, ".claude-plugin", "plugin.json"))
			if err == nil {
				err = errors.Join(os.MkdirAll(filepath.Join(plugin, ".claude-plugin"), 0o700), os.WriteFile(filepath.Join(plugin, ".claude-plugin", "plugin.json"), data, 0o600))
			}
			if err != nil {
				t.Fatal(err)
			}
		case line == "test-notification --probe":
			return "agent-chime-engine 1\n", nil
		case line == "--version":
			return "", errors.New("no engine runs in tests")
		}
		return "", nil
	}
	return app, claude, plugin
}

func TestSetUpAndRemoveClaude(t *testing.T) {
	var calls [][]string
	app, claude, _ := claudeApp(t, &calls)
	claudeDir := os.Getenv("CLAUDE_CONFIG_DIR")
	wantActions(t, app, "claude", Actions{SetUp: "setup", Folder: claudeDir, Found: true})
	got, err := app.SetUp("claude")
	if err != nil || got.Message != "Claude Code is set up." || got.NextStep != "Start a new Claude Code session." {
		t.Fatalf("SetUp = %+v, %v", got, err)
	}
	bin := filepath.Join(bundleDir(), "bin", "claude-notifications-"+runtime.GOOS+"-"+runtime.GOARCH)
	var ran []string
	for _, c := range calls {
		if c[0] == claude || c[0] == bin && c[1] != "test-notification" && c[1] != "--version" {
			ran = append(ran, strings.Join(c[1:4], " "))
		}
	}
	// The bundled engine prepares the shared runtime first; claude is the one found.
	if want := []string{"internal-install-runtime --stage " + filepath.Join(bundleDir(), "bin"), "plugin marketplace add", "plugin install claude-notifications-go@agent-chime",
		"internal-install-runtime --stage " + filepath.Join(bundleDir(), "bin"), "config init --json", "internal-install-runtime --remove --consumer"}; !slices.Equal(ran, want) {
		t.Fatalf("ran %q", ran)
	}
	// Listed: Remove is offered (a setup stopped halfway can be removed too).
	wantActions(t, app, "claude", Actions{SetUp: "repair", Remove: true, Folder: claudeDir, Found: true})
	calls = nil
	if got, err := app.Remove("claude"); err != nil || got.Message != "Agent Chime's setup is removed from Claude Code." {
		t.Fatalf("Remove = %+v, %v", got, err)
	}
	if !slices.ContainsFunc(calls, func(c []string) bool {
		return slices.Equal(c, []string{claude, "plugin", "uninstall", "claude-notifications-go@agent-chime"})
	}) {
		t.Fatalf("ran %q", calls)
	}
}

// The original installed after ours: every agent is "Set up by another
// installation", and only Claude Code's row still offers Remove, for Agent
// Chime's own plugin and marketplace.
func TestRemoveOurClaudeNextToTheOriginal(t *testing.T) {
	var calls [][]string
	app, claude, plugin := claudeApp(t, &calls)
	claudeDir := os.Getenv("CLAUDE_CONFIG_DIR")
	_, gemini := openCodeGemini(t)
	ourClaudePlugin(t, plugin, "claude-notifications-go@claude-notifications-go", filepath.Join(claudeDir, "plugins", "cache", "claude-notifications-go", "claude-notifications-go", "1.51.6"))
	wantActions(t, app, "claude", Actions{Other: true, Remove: true, Reason: otherReason, Folder: claudeDir, Found: true})
	wantActions(t, app, "gemini", Actions{Other: true, Reason: otherReason, Folder: gemini})
	if _, err := app.SetUp("claude"); err == nil || err.Error() != otherReason {
		t.Fatalf("SetUp = %v", err)
	}
	// The settings file and sessions are shared with the original's plugin.
	path := sharedSettings(t, "claude")
	seedSessions(t, app, "claude")
	if _, err := app.Remove("claude"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), `"volume":0.5`) || len(sessionNames(t, app)) != 3 {
		t.Fatalf("Remove forgot what it shares: %s, %v", data, err)
	}
	for _, c := range calls {
		if strings.Contains(strings.Join(c, " "), "@claude-notifications-go") {
			t.Fatalf("ran %q", c)
		}
	}
	if !slices.ContainsFunc(calls, func(c []string) bool {
		return slices.Equal(c, []string{claude, "plugin", "marketplace", "remove", "agent-chime"})
	}) {
		t.Fatalf("ran %q", calls)
	}
	// Without ours, nothing is offered.
	if err := os.WriteFile(filepath.Join(claudeDir, "plugins", "installed_plugins.json"), []byte(`{"plugins":{"claude-notifications-go@claude-notifications-go":[{"scope":"user","installPath":"/q"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	wantActions(t, app, "claude", Actions{Other: true, Reason: otherReason, Folder: claudeDir, Found: true})
}

// A Mac set up the old way, with OpenCode or Gemini CLI running from Claude
// Code's plugin folder: setting them up and removing Claude Code are refused.
func TestSharedClaudeEngineFailSafe(t *testing.T) {
	const refused = "OpenCode, Gemini CLI or Antigravity still use Claude Code's engine. Remove them first."
	var calls [][]string
	app, _, plugin := claudeApp(t, &calls)
	opencode, gemini := openCodeGemini(t)
	if err := errors.Join(os.MkdirAll(opencode, 0o700), os.MkdirAll(gemini, 0o700)); err != nil {
		t.Fatal(err)
	}
	engineBin := filepath.Join(plugin, "claude-notifications-darwin-arm64")
	if err := errors.Join(os.MkdirAll(plugin, 0o700), os.WriteFile(engineBin, nil, 0o700)); err != nil {
		t.Fatal(err)
	}
	setuptest.Record(t, app.controlRoot, plugin, map[string]installruntime.Consumer{
		"claude-hooks": {RuntimeRoot: plugin}, "opencode-notifications": {Commands: []string{engineBin, "opencode-event"}}})
	ourClaudePlugin(t, plugin)
	wantActions(t, app, "opencode", Actions{Remove: true, Reason: refused, Folder: opencode, Found: true})
	wantActions(t, app, "gemini", Actions{Reason: refused, Folder: gemini, Found: true})
	_, openCodeErr := app.SetUp("opencode")
	_, removeErr := app.Remove("claude")
	if openCodeErr == nil || openCodeErr.Error() != refused || removeErr == nil || removeErr.Error() != refused {
		t.Fatalf("SetUp(opencode) = %v, Remove(claude) = %v", openCodeErr, removeErr)
	}
	for _, c := range calls {
		if c[1] != "test-notification" && c[1] != "--version" {
			t.Fatalf("ran %q", c)
		}
	}
	// Claude Code's own setup stays open.
	if got, err := app.Actions("claude"); err != nil || got.SetUp != "repair" || !got.Remove {
		t.Fatalf("Actions(claude) = %+v, %v", got, err)
	}
}

// Our plugin installed from Terminal first: the record is rooted in Claude
// Code's plugin folder with Claude Code alone. Setting up OpenCode or Gemini
// CLI is refused and says to remove Claude Code in the app; Remove runs as
// usual, and then OpenCode and Gemini CLI can be set up on a fresh root.
func TestClaudeSetUpFromTerminalFailSafe(t *testing.T) {
	const refused = "Claude Code was set up from Terminal. Remove Claude Code in Agent Chime first, then set these up."
	var calls [][]string
	app, claude, plugin := claudeApp(t, &calls)
	opencode, gemini := openCodeGemini(t)
	if err := errors.Join(os.MkdirAll(opencode, 0o700), os.MkdirAll(gemini, 0o700), os.MkdirAll(filepath.Join(plugin, "bin"), 0o700),
		os.WriteFile(filepath.Join(plugin, "bin", "claude-notifications-darwin-arm64"), nil, 0o700)); err != nil {
		t.Fatal(err)
	}
	// Codex set up in the app too: Claude Code is removed last, and nothing else is set up meanwhile.
	codexRoot := filepath.Join(os.Getenv("CODEX_HOME"), "agent-notifications")
	setuptest.Record(t, app.controlRoot, plugin, map[string]installruntime.Consumer{"claude-hooks": {RuntimeRoot: plugin}, "codex:" + codexRoot: {RuntimeRoot: codexRoot}})
	ourClaudePlugin(t, plugin)
	for _, agent := range []string{"codex", "opencode", "gemini"} {
		if got, err := app.Actions(agent); err != nil || got.SetUp != "" || got.Reason != refused {
			t.Fatalf("Actions(%s) = %+v, %v", agent, got, err)
		}
		if _, err := app.SetUp(agent); err == nil || err.Error() != refused {
			t.Fatalf("SetUp(%s) = %v", agent, err)
		}
	}
	calls = nil
	if _, err := app.Remove("claude"); err == nil || err.Error() != "Claude Code was set up from Terminal. Remove the other agents first, then remove Claude Code." {
		t.Fatalf("Remove(claude) with Codex left = %v", err)
	}
	for _, c := range calls {
		if c[1] != "test-notification" && c[1] != "--version" {
			t.Fatalf("ran %q", c)
		}
	}
	// Codex removed: Claude Code alone.
	setuptest.Record(t, app.controlRoot, plugin, map[string]installruntime.Consumer{"claude-hooks": {RuntimeRoot: plugin}})
	wantActions(t, app, "opencode", Actions{Reason: refused, Folder: opencode, Found: true})
	wantActions(t, app, "gemini", Actions{Reason: refused, Folder: gemini, Found: true})
	if got, err := app.Actions("claude"); err != nil || !got.Remove {
		t.Fatalf("Actions(claude) = %+v, %v", got, err)
	}
	calls = nil
	if _, err := app.Remove("claude"); err != nil {
		t.Fatalf("Remove(claude) = %v", err)
	}
	unhook := []string{filepath.Join(bundleDir(), "bin", engineName(runtime.GOOS, runtime.GOARCH)), "internal-install-runtime", "--remove", "--consumer", "claude-hooks",
		"--target", filepath.Join(plugin, "bin"), "--control-root", app.controlRoot}
	want := [][]string{unhook, {claude, "plugin", "uninstall", "claude-notifications-go@agent-chime"}, {claude, "plugin", "marketplace", "remove", "agent-chime"}}
	ran := slices.DeleteFunc(calls, func(c []string) bool { return c[1] == "test-notification" || c[1] == "--version" })
	if !slices.EqualFunc(ran, want, slices.Equal) {
		t.Fatalf("ran %q\nwant %q", ran, want)
	}
	if l, _, err := installruntime.ReadOwnership(app.controlRoot); err != nil || l.RuntimeRoot != "" || len(l.Consumers) != 0 {
		t.Fatalf("record after Remove: %+v, %v", l, err)
	}
	wantActions(t, app, "opencode", Actions{SetUp: "setup", Folder: opencode, Found: true})
	wantActions(t, app, "gemini", Actions{SetUp: "setup", Folder: gemini, Found: true})
	calls = nil
	if _, err := app.SetUp("gemini"); err != nil {
		t.Fatal(err)
	}
	if runs := runsOf(calls, "setup-gemini"); len(runs) != 1 || !slices.Contains(runs[0], "--runtime-root") ||
		runs[0][slices.Index(runs[0], "--runtime-root")+1] != filepath.Join(app.controlRoot, "runtime") {
		t.Fatalf("runs %q", runs)
	}
}

// Terminal first, and an entry the app does not know shares the record's root:
// Claude Code is not the last, so removing it is refused.
func TestClaudeSetUpFromTerminalWithUnknownConsumer(t *testing.T) {
	var calls [][]string
	app, _, plugin := claudeApp(t, &calls)
	if err := errors.Join(os.MkdirAll(filepath.Join(plugin, "bin"), 0o700), os.WriteFile(filepath.Join(plugin, "bin", "claude-notifications-darwin-arm64"), nil, 0o700)); err != nil {
		t.Fatal(err)
	}
	setuptest.Record(t, app.controlRoot, plugin, map[string]installruntime.Consumer{"claude-hooks": {RuntimeRoot: plugin}, "portable:cursor": {RuntimeRoot: plugin}})
	ourClaudePlugin(t, plugin)
	if _, err := app.Remove("claude"); err == nil || err.Error() != "Claude Code was set up from Terminal. Remove the other agents first, then remove Claude Code." {
		t.Fatalf("Remove(claude) = %v", err)
	}
	for _, c := range calls {
		if c[1] != "test-notification" && c[1] != "--version" {
			t.Fatalf("ran %q", c)
		}
	}
}

// Review Focus 4, the app's part: Claude Code first, then Gemini CLI, then
// Remove Claude Code while Gemini CLI stays. The record's root is the prepared
// one, never Claude Code's plugin folder, so nothing is refused and Gemini
// CLI's entry and the root are untouched by the removal.
func TestClaudeFirstThenGeminiThenRemoveClaude(t *testing.T) {
	var calls [][]string
	app, _, plugin := claudeApp(t, &calls)
	_, gemini := openCodeGemini(t)
	if err := os.MkdirAll(gemini, 0o700); err != nil {
		t.Fatal(err)
	}
	runtimeRoot := filepath.Join(app.controlRoot, "runtime")
	record := func() (string, []string) {
		t.Helper()
		l, _, err := installruntime.ReadOwnership(app.controlRoot)
		if err != nil {
			t.Fatal(err)
		}
		return l.RuntimeRoot, slices.Sorted(maps.Keys(l.Consumers))
	}
	if _, err := app.SetUp("claude"); err != nil {
		t.Fatal(err)
	}
	if root, consumers := record(); root != runtimeRoot || !slices.Equal(consumers, []string{"claude-hooks"}) {
		t.Fatalf("after Claude Code: root %s, consumers %v (the preparation is retired)", root, consumers)
	}
	wantActions(t, app, "gemini", Actions{SetUp: "setup", Folder: gemini, Found: true})
	calls = nil
	if _, err := app.SetUp("gemini"); err != nil {
		t.Fatal(err)
	}
	if runs := runsOf(calls, "setup-gemini"); len(runs) != 1 || slices.Contains(runs[0], "--runtime-root") {
		t.Fatalf("runs %q", runs)
	}
	calls = nil
	if _, err := app.Remove("claude"); err != nil {
		t.Fatal(err)
	}
	unhook := []string{filepath.Join(bundleDir(), "bin", engineName(runtime.GOOS, runtime.GOARCH)), "internal-install-runtime", "--remove", "--consumer", "claude-hooks",
		"--target", filepath.Join(plugin, "bin"), "--control-root", app.controlRoot}
	ran := slices.DeleteFunc(calls, func(c []string) bool { return c[1] == "test-notification" || c[1] == "--version" })
	if len(ran) != 3 || !slices.Equal(ran[0], unhook) { // the record's own root, then the plugin and the marketplace
		t.Fatalf("ran %q", ran)
	}
	if root, consumers := record(); root != runtimeRoot || !slices.Equal(consumers, []string{"gemini-notifications"}) {
		t.Fatalf("after Remove: root %s, consumers %v", root, consumers)
	}
	wantActions(t, app, "gemini", Actions{SetUp: "repair", Remove: true, Folder: gemini, Found: true})
}
