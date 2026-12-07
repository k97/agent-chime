package settings

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
)

// Gemini's engine reads the shared file, so the app edits only its agents.gemini profile there.
func TestGeminiCuesWriteAgentsGemini(t *testing.T) {
	shared := setup(t)
	root := t.TempDir()
	write(t, shared, `{"schemaVersion":2,"notifications":{"desktop":{"enabled":true,"sound":false}},"agents":{"cursor":{"notifications":{"desktop":{"sound":true}}}}}`)

	v, err := LoadGemini("gemini", root)
	if err != nil {
		t.Fatal(err)
	}
	want := CueView{Agent: "gemini", Path: shared, Revision: v.Revision, DesktopEnabled: true,
		Events: []Cue{{Status: "task_complete", Enabled: true}, {Status: "permission_request", Enabled: true}}}
	if v.Revision == "" || !reflect.DeepEqual(v, want) {
		t.Fatalf("view %+v", v)
	}
	v, err = SaveGemini("gemini", root, v.Revision, []CueChange{{Field: "sound", On: true}, {Status: "permission_request", Field: "enabled"}})
	if err != nil {
		t.Fatal(err)
	}
	if !v.SystemSound || !v.SoundOverridden || v.Events[1].Enabled || !v.Events[1].Overridden || !v.Events[0].Enabled {
		t.Fatalf("after save: %+v", v)
	}
	m := decode(t, readFile(t, shared))
	if at(m, "agents", "gemini", "notifications", "desktop", "systemSound") != true ||
		at(m, "agents", "gemini", "notifications", "desktop", "sound") != true ||
		at(m, "agents", "gemini", "statuses", "permission_request", "enabled") != false {
		t.Fatalf("profile leaves: %v", m)
	}
	if at(m, "notifications", "desktop", "sound") != false || at(m, "notifications", "desktop", "systemSound") != nil ||
		at(m, "statuses") != nil || at(m, "agents", "cursor", "notifications", "desktop", "sound") != true {
		t.Fatalf("other settings changed: %v", m)
	}

	v, err = SaveGemini("gemini", root, v.Revision, []CueChange{{Field: "sound", Inherit: true}, {Status: "permission_request", Field: "enabled", Inherit: true}})
	if err != nil || v.SoundOverridden || v.Events[1].Overridden || !v.Events[1].Enabled {
		t.Fatalf("inherit: %+v, %v", v, err)
	}
	if m = decode(t, readFile(t, shared)); at(m, "agents", "gemini", "notifications", "desktop", "systemSound") != nil ||
		at(m, "agents", "gemini", "statuses", "permission_request", "enabled") != nil {
		t.Fatalf("leaves left: %v", m)
	}
}

func TestGeminiRefusals(t *testing.T) {
	shared := setup(t)
	write(t, shared, plainCursor)
	root := t.TempDir()
	rev := load(t, "", "").Revision
	for _, c := range []CueChange{
		{Status: "agent_stopping", Field: "enabled", On: true},
		{Status: "question", Field: "enabled", On: true},
		{Field: "volume", On: true},
	} {
		if _, err := SaveGemini("gemini", root, rev, []CueChange{c}); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	// A stale revision writes nothing.
	outside := `{"schemaVersion":2,"notifications":{"desktop":{"enabled":false}}}`
	write(t, shared, outside)
	_, err := SaveGemini("gemini", root, rev, []CueChange{{Field: "sound", On: true}})
	wantCode(t, err, config.ConfigConflict)
	if string(readFile(t, shared)) != outside {
		t.Fatal("outside edit lost")
	}
}

// Like Load, LoadGemini creates a missing shared file; the engine would read the same one.
func TestLoadGeminiCreatesTheSharedFile(t *testing.T) {
	shared := setup(t)
	if _, err := LoadGemini("gemini", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if b := readFile(t, shared); !bytes.Contains(b, []byte("schemaVersion")) {
		t.Fatalf("shared file: %s", b)
	}
}
