package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

func TestSessions(t *testing.T) {
	// The store needs a control root it can create privately itself.
	store := sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
	app := &App{sessions: store}

	v, err := app.Sessions()
	if err != nil || v.Default != "notify" || v.Sessions == nil || len(v.Sessions) != 0 {
		t.Fatalf("empty store: %#v, %v", v, err)
	}

	if err := store.Seen("codex", "S", sessionquiet.Info{Name: "web", Branch: "fix/login"}); err != nil {
		t.Fatal(err)
	}
	v, err = app.Sessions()
	if err != nil || len(v.Sessions) != 1 {
		t.Fatalf("one session: %#v, %v", v, err)
	}
	row := v.Sessions[0]
	if row.Agent != "Codex" || row.Name != "web" || row.Branch != "fix/login" || row.Level != "notify" || row.LastSeen <= 0 {
		t.Fatalf("row: %#v", row)
	}

	v, err = app.SetSessionLevel(row.Key, "mute_all")
	if err != nil || v.Sessions[0].Level != "mute_all" || store.Level("codex", "S") != sessionquiet.MuteAll {
		t.Fatalf("set level: %#v, %v", v, err)
	}
	v, err = app.SetDefaultLevel("quiet")
	if err != nil || v.Default != "quiet" || store.DefaultLevel() != sessionquiet.Quiet {
		t.Fatalf("set default: %#v, %v", v, err)
	}

	// Every refused save is an error, and changes nothing.
	for name, save := range map[string]func() (SessionsView, error){
		"bad key":       func() (SessionsView, error) { return app.SetSessionLevel("../default", "quiet") },
		"unknown key":   func() (SessionsView, error) { return app.SetSessionLevel(strings.Repeat("0", 64), "quiet") },
		"bad level":     func() (SessionsView, error) { return app.SetSessionLevel(row.Key, "loud") },
		"bad default":   func() (SessionsView, error) { return app.SetDefaultLevel("loud") },
		"empty default": func() (SessionsView, error) { return app.SetDefaultLevel("") },
	} {
		if _, err := save(); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
	if store.Level("codex", "S") != sessionquiet.MuteAll || store.DefaultLevel() != sessionquiet.Quiet {
		t.Error("a refused save changed a level")
	}
}

func TestSessionsAgentNames(t *testing.T) {
	store := sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
	want := map[string]string{"claude": "Claude", "codex": "Codex", "qoder": "Qoder", "gemini": "Gemini",
		"cursor": "Cursor", "pi": "Pi", "opencode": "OpenCode"}
	for provider := range want {
		if err := store.Seen(provider, "S", sessionquiet.Info{Name: provider}); err != nil {
			t.Fatal(err)
		}
	}
	v, err := (&App{sessions: store}).Sessions()
	if err != nil || len(v.Sessions) != len(want) {
		t.Fatalf("%#v, %v", v, err)
	}
	for _, row := range v.Sessions {
		if row.Agent != want[row.Name] {
			t.Errorf("%s shows as %q", row.Name, row.Agent)
		}
	}
}
