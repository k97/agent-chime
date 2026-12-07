package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/desktop/internal/observertest"
	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

// sharedSettings writes the shared file with sound choices for agent and for claude.
func sharedSettings(t *testing.T, agent string) string {
	t.Helper()
	s, err := config.Resolve(config.SnapshotEnv())
	if err != nil {
		t.Fatal(err)
	}
	file := `{"schemaVersion":2,"agents":{"` + agent + `":{"notifications":{"desktop":{"volume":0.5,"sound":true}}},` +
		`"claude":{"notifications":{"desktop":{"sound":true}}}}}`
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	return s.Path
}

// seedSessions gives the app two sessions of agent and one of claude.
func seedSessions(t *testing.T, app *App, agent string) {
	t.Helper()
	app.sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
	for id, provider := range map[string]string{"a": agent, "b": agent, "c": "claude"} {
		if err := app.sessions.Seen(provider, id, sessionquiet.Info{Name: id}); err != nil {
			t.Fatal(err)
		}
	}
}

func sessionNames(t *testing.T, app *App) []string {
	t.Helper()
	list, err := app.sessions.List(sessionquiet.ListLimit)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range list {
		names = append(names, s.Name)
	}
	slices.Sort(names)
	return names
}

func wantForgotten(t *testing.T, app *App, path, agent string, forgotten bool) {
	t.Helper()
	var doc struct {
		Agents map[string]map[string]map[string]map[string]any
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &doc) != nil {
		t.Fatalf("settings: %s, %v", data, err)
	}
	if _, kept := doc.Agents[agent]["notifications"]["desktop"]["volume"]; kept == forgotten {
		t.Fatalf("%s leaves: %s", agent, data)
	}
	if doc.Agents["claude"]["notifications"]["desktop"]["sound"] != true {
		t.Fatalf("claude's leaf changed: %s", data)
	}
	want := []string{"a", "b", "c"}
	if forgotten {
		want = []string{"c"}
	}
	if got := sessionNames(t, app); !slices.Equal(got, want) {
		t.Fatalf("sessions %v, want %v", got, want)
	}
}

func TestRemoveForgetsSettingsAndSessions(t *testing.T) {
	t.Run("codex", func(t *testing.T) {
		app, _, _ := setupApp(t)
		mustSetUp(t, app)
		path := sharedSettings(t, "codex")
		seedSessions(t, app, "codex")
		if got, err := app.Remove("codex"); err != nil || got.Message != "Agent Chime's hooks are removed from Codex." {
			t.Fatalf("Remove = %+v, %v", got, err)
		}
		wantForgotten(t, app, path, "codex", true)
	})
	t.Run("gemini", func(t *testing.T) {
		app, _, _ := setupApp(t)
		openCodeGemini(t)
		var calls [][]string
		app.run = engineRuns(&calls, nil)
		app.controlRoot, _ = observertest.Gemini(t, "", engineFiles(t)("engine"), "gemini-event")
		path := sharedSettings(t, "gemini")
		seedSessions(t, app, "gemini")
		if got, err := app.Remove("gemini"); err != nil || got.Message != "Agent Chime's setup is removed from Gemini CLI." {
			t.Fatalf("Remove = %+v, %v", got, err)
		}
		wantForgotten(t, app, path, "gemini", true)
	})
}

func TestRemoveFailureKeepsSettings(t *testing.T) {
	app, _, _ := setupApp(t)
	openCodeGemini(t)
	var calls [][]string
	app.run = engineRuns(&calls, map[string]string{"setup-gemini": "setup-gemini: the CLI failed\n"})
	app.controlRoot, _ = observertest.Gemini(t, "", engineFiles(t)("engine"), "gemini-event")
	path := sharedSettings(t, "gemini")
	seedSessions(t, app, "gemini")
	if _, err := app.Remove("gemini"); err == nil || len(runsOf(calls, "setup-gemini")) != 1 {
		t.Fatalf("Remove = %v, calls %q", err, calls)
	}
	wantForgotten(t, app, path, "gemini", false)
}

// A refused forget does not fail the removal; it is told in one sentence.
func TestRemoveReportsWhatItCouldNotForget(t *testing.T) {
	app, _, _ := setupApp(t)
	mustSetUp(t, app)
	path := sharedSettings(t, "codex")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":2,"agents":{"codex":{"mystery":{"x":1}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := app.Remove("codex")
	if err != nil || !strings.HasPrefix(got.Message, "Agent Chime's hooks are removed from Codex. Its sound choices could not be cleared: ") {
		t.Fatalf("Remove = %+v, %v", got, err)
	}
}

func TestRemoveForgetsOpenCodeCues(t *testing.T) { testRemoveOpenCode(t, nil) }

// The cues go before the removal, so a failed removal keeps the sessions but not the cues.
func TestRemoveOpenCodeFailureKeepsSessionsNotCues(t *testing.T) {
	testRemoveOpenCode(t, map[string]string{"setup-opencode": "setup-opencode: the CLI failed\n"})
}

func testRemoveOpenCode(t *testing.T, failure map[string]string) {
	app, _, _ := setupApp(t)
	root := observertest.OpenCode(t, true)
	opencode, _ := openCodeGemini(t)
	if err := os.MkdirAll(opencode, 0o700); err != nil {
		t.Fatal(err)
	}
	oldOS, oldArch, oldRun := goos, goarch, runIO
	t.Cleanup(func() { goos, goarch, runIO = oldOS, oldArch, oldRun })
	goos, goarch = "linux", "amd64"
	file := filepath.Join(root, "agent-notifications.json")
	// Keep the registration's own fields (route) and add the cues around them.
	rewrite := func(change func(doc map[string]any)) error {
		var doc map[string]any
		data, err := os.ReadFile(file)
		if err != nil || json.Unmarshal(data, &doc) != nil {
			t.Fatalf("policy %s: %v", data, err)
		}
		change(doc)
		out, _ := json.Marshal(doc)
		return os.WriteFile(file, out, 0o600)
	}
	if err := rewrite(func(doc map[string]any) {
		doc["notifications"] = map[string]any{"desktop": map[string]any{"enabled": false, "sound": true}}
	}); err != nil {
		t.Fatal(err)
	}
	// The fake engine applies a remove edit by dropping the keys it names.
	runIO = func(_ context.Context, _ string, stdin []byte, args ...string) (string, string, error) {
		if args[1] == "inspect" {
			return `{"valid":true,"revision":"rev-1"}`, "", nil
		}
		var edit struct{ Remove []string }
		if err := json.Unmarshal(stdin, &edit); err != nil {
			t.Fatalf("edit %s", stdin)
		}
		return "", "", rewrite(func(doc map[string]any) {
			for _, p := range edit.Remove {
				parts := strings.Split(p, "/")
				delete(doc[parts[1]].(map[string]any)[parts[2]].(map[string]any), parts[3])
			}
		})
	}
	app.controlRoot = root
	var calls [][]string
	app.run = engineRuns(&calls, failure)
	seedSessions(t, app, "opencode")
	if v, err := app.LoadCues("opencode"); err != nil || v.DesktopEnabled {
		t.Fatalf("before: %+v, %v", v, err)
	}
	_, err := app.Remove("opencode")
	want := []string{"c"}
	if failure != nil {
		want = []string{"a", "b", "c"}
		if err == nil || len(runsOf(calls, "setup-opencode")) != 1 {
			t.Fatalf("Remove = %v, calls %q", err, calls)
		}
	} else if err != nil {
		t.Fatal(err)
	}
	if got := sessionNames(t, app); !slices.Equal(got, want) {
		t.Fatalf("sessions %v, want %v", got, want)
	}
	var v settings.CueView
	v, err = settings.LoadOpenCode(context.Background(), settings.OpenCodeSource{ControlRoot: root, Config: file, RuntimeRoot: filepath.Join(filepath.Dir(root), "runtime")},
		func(ctx context.Context, stdin []byte, args ...string) (string, string, error) {
			return runIO(ctx, "", stdin, args...)
		})
	if err != nil || !v.DesktopEnabled || v.SystemSound {
		t.Fatalf("after: %+v, %v", v, err)
	}
}

// Both clears failing make one sentence.
func TestRemoveJoinsForgetErrors(t *testing.T) {
	app, _, _ := setupApp(t)
	mustSetUp(t, app)
	path := sharedSettings(t, "codex")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":2,"agents":{"codex":{"mystery":{"x":1}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	app.sessions = sessionquiet.New(notDir)
	got, err := app.Remove("codex")
	if err != nil || strings.Contains(got.Message, "\n") || !strings.Contains(got.Message, "; ") || strings.Count(got.Message, ".") < 2 {
		t.Fatalf("Remove = %q, %v", got.Message, err)
	}
}
