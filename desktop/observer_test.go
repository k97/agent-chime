package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/internal/observertest"
	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/internal/testenv"
)

// An observer agent never becomes an install: nothing that probes, plays or sends reaches it.
func TestObserverNeverBecomesAnInstall(t *testing.T) {
	testenv.Set(t, t.TempDir())
	app := &App{controlRoot: observertest.OpenCode(t, true), installs: []engine.Install{}}
	found, err := app.Observers()
	if err != nil || len(found) != 1 || found[0].Agent != "opencode" || found[0].SharedFile {
		t.Fatalf("Observers = %+v, %v", found, err)
	}
	if _, err := app.Load("opencode"); err == nil {
		t.Error("Load accepted an observer")
	}
	if err := app.SendTest("opencode", "task_complete"); err == nil {
		t.Error("SendTest accepted an observer")
	}
	if err := app.Play("opencode", "x", 1); err == nil {
		t.Error("Play accepted an observer")
	}
	if len(app.installs) != 0 {
		t.Errorf("installs = %+v", app.installs)
	}
}

func TestSaveCuesRefusals(t *testing.T) {
	testenv.Set(t, t.TempDir())
	root, config := observertest.Cursor(t, false)
	app := &App{controlRoot: root}
	before, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	off := []settings.CueChange{{Field: "enabled"}}
	const reason = "Desktop notifications weren't allowed when Cursor CLI was set up. Run its setup again with desktop allowed."
	if _, err := app.SaveCues("cursor", "any", off); err == nil || err.Error() != reason {
		t.Errorf("SaveCues without consent: %v", err)
	}
	if _, err := app.LoadCues("cursor"); err == nil || err.Error() != reason {
		t.Errorf("LoadCues without consent: %v", err)
	}
	for _, agent := range []string{"gemini", "", "opencode"} { // opencode: not registered here
		if _, err := app.SaveCues(agent, "any", off); err == nil || !strings.Contains(err.Error(), "unsupported agent") {
			t.Errorf("SaveCues(%q) = %v", agent, err)
		}
	}
	if after, err := os.ReadFile(config); err != nil || string(after) != string(before) {
		t.Errorf("settings changed: %v", err)
	}
}

func TestCursorCuesThroughTheApp(t *testing.T) {
	testenv.Set(t, t.TempDir())
	root, config := observertest.Cursor(t, true)
	app := &App{controlRoot: root}
	v, err := app.LoadCues("cursor")
	if err != nil || v.Path != config || !v.DesktopEnabled {
		t.Fatalf("LoadCues = %+v, %v", v, err)
	}
	v, err = app.SaveCues("cursor", v.Revision, []settings.CueChange{{Field: "enabled"}})
	if err != nil || v.DesktopEnabled {
		t.Fatalf("SaveCues = %+v, %v", v, err)
	}
	// SharedFile follows the file itself, however it is named.
	shared, err := settings.Load("", "")
	if err != nil {
		t.Fatal(err)
	}
	found, err := app.Observers()
	if err != nil || len(found) != 1 || found[0].SharedFile {
		t.Fatalf("own file: %+v, %v", found, err)
	}
	if err := errors.Join(os.Remove(shared.Path), os.Link(config, shared.Path)); err != nil {
		t.Fatal(err)
	}
	if found, err = app.Observers(); err != nil || len(found) != 1 || !found[0].SharedFile {
		t.Fatalf("shared file: %+v, %v", found, err)
	}
}

// Gemini's engine reads the shared file, so its tab edits agents.gemini there.
func TestGeminiCuesThroughTheApp(t *testing.T) {
	testenv.Set(t, t.TempDir())
	root, _ := observertest.Gemini(t, `{"geminiNotifications":{"desktop":true,"webhook":false}}`, "/engine", "gemini-event")
	app := &App{controlRoot: root}
	found, err := app.Observers()
	if err != nil || len(found) != 1 || found[0].Agent != "gemini" || found[0].Config != "" {
		t.Fatalf("Observers = %+v, %v", found, err)
	}
	v, err := app.LoadCues("gemini")
	shared, sharedErr := settings.Load("", "")
	if err != nil || sharedErr != nil || v.Agent != "gemini" || v.Path != shared.Path || len(v.Events) != 2 {
		t.Fatalf("LoadCues = %+v, %v (%v)", v, err, sharedErr)
	}
	v, err = app.SaveCues("gemini", v.Revision, []settings.CueChange{{Status: "task_complete", Field: "enabled"}})
	if err != nil || v.Events[0].Enabled || !v.Events[0].Overridden {
		t.Fatalf("SaveCues = %+v, %v", v, err)
	}
	if _, err := app.SaveCues("gemini", v.Revision, []settings.CueChange{{Status: "agent_stopping", Field: "enabled"}}); err == nil {
		t.Fatal("accepted another agent's event")
	}
}

// Only the agents with a case of their own load cues: Qoder and Pi are observers
// too, and must never be read as OpenCode.
func TestLoadCuesUnknownAgentErrors(t *testing.T) {
	testenv.Set(t, t.TempDir())
	root, _ := observertest.Qoder(t, true, "/engine", "qoder-event")
	app := &App{controlRoot: root}
	if _, err := app.LoadCues("qoder"); err == nil || !strings.Contains(err.Error(), "unsupported agent") {
		t.Errorf("LoadCues(qoder) = %v", err)
	}
	if _, err := app.SaveCues("qoder", "any", []settings.CueChange{{Field: "enabled"}}); err == nil || !strings.Contains(err.Error(), "unsupported agent") {
		t.Errorf("SaveCues(qoder) = %v", err)
	}
}

// Antigravity's engine reads the shared file, so its tab edits agents.antigravity there.
func TestAntigravityCuesThroughTheApp(t *testing.T) {
	testenv.Set(t, t.TempDir())
	root, _ := observertest.Antigravity(t, `{"antigravityNotifications":{"desktop":true,"webhook":false}}`, "/engine", "antigravity-event")
	app := &App{controlRoot: root}
	found, err := app.Observers()
	if err != nil || len(found) != 1 || found[0].Agent != "antigravity" || found[0].Config != "" {
		t.Fatalf("Observers = %+v, %v", found, err)
	}
	v, err := app.LoadCues("antigravity")
	if err != nil || v.Agent != "antigravity" || len(v.Events) != 1 || v.Events[0].Status != "task_complete" {
		t.Fatalf("LoadCues = %+v, %v", v, err)
	}
	v, err = app.SaveCues("antigravity", v.Revision, []settings.CueChange{{Status: "task_complete", Field: "enabled"}})
	if err != nil || v.Events[0].Enabled || !v.Events[0].Overridden {
		t.Fatalf("SaveCues = %+v, %v", v, err)
	}
}

// The OpenCode engine is run only as discovered for that very call: a binary
// changed since the screen loaded is never run again. The runner is a fake.
func TestOpenCodeCuesUseAFreshObserver(t *testing.T) {
	testenv.Set(t, t.TempDir())
	root := observertest.OpenCode(t, true)
	var calls []string
	oldOS, oldArch, oldRun := goos, goarch, runIO
	t.Cleanup(func() { goos, goarch, runIO = oldOS, oldArch, oldRun })
	goos, goarch = "linux", "amd64"
	runIO = func(_ context.Context, bin string, _ []byte, args ...string) (string, string, error) {
		calls = append(calls, filepath.Base(bin)+" "+strings.Join(args[:2], " "))
		return `{"valid":true,"revision":"rev-1"}`, "", nil
	}
	app := &App{controlRoot: root}
	v, err := app.LoadCues("opencode")
	if err != nil || v.Revision != "rev-1" || v.ReadOnly != "" || v.Path != filepath.Join(root, "agent-notifications.json") {
		t.Fatalf("LoadCues = %+v, %v", v, err)
	}
	off := []settings.CueChange{{Field: "enabled"}}
	if _, err := app.SaveCues("opencode", v.Revision, off); err != nil {
		t.Fatal(err)
	}
	const bin = "claude-notifications-linux-amd64 "
	if !slices.Contains(calls, bin+"config edit") {
		t.Fatalf("calls = %q", calls)
	}
	found, err := app.Observers()
	if err != nil || len(found) != 1 {
		t.Fatal(found, err)
	}
	data, err := os.ReadFile(found[0].Binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(found[0].Binary, append(data, 'x'), 0o700); err != nil {
		t.Fatal(err)
	}
	calls = nil
	if _, err := app.SaveCues("opencode", v.Revision, off); err == nil || !strings.Contains(err.Error(), "doesn't check out") || len(calls) != 0 {
		t.Fatalf("changed binary: %v, calls %q", err, calls)
	}
}

func TestDiagnosticsListsObservers(t *testing.T) {
	testenv.Set(t, t.TempDir())
	root := observertest.OpenCode(t, false)
	home := filepath.Dir(root)
	found, err := engine.Observers(t.Context(), "linux", "amd64", root)
	if err != nil {
		t.Fatal(err)
	}
	none := func(string) string { return "" }
	got := report("test system", "web", nil, found, nil, home, none, nil)
	sep := string(filepath.Separator)
	for _, want := range []string{
		"- OpenCode: Desktop notifications weren't allowed", "OpenCode (reports events only)", "State: no-consent",
		"Settings file: ~" + sep + "control" + sep + "agent-notifications.json",
		"Reason: Desktop notifications weren't allowed when OpenCode was set up.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, home) {
		t.Errorf("leaked %q in\n%s", home, got)
	}
	got = report("test system", "web", nil, nil, errors.New("could not read "+home+sep+"control token=hunter2"), home, none, nil)
	if !strings.Contains(got, "- Other agents: could not read ~"+sep+"control token=<redacted>") || strings.Contains(got, "none found") {
		t.Errorf("discovery error:\n%s", got)
	}
}
