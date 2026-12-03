package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
)

const plainCursor = `{"schemaVersion":2,"notifications":{"desktop":{"enabled":true,"sound":false}}}`

// cursorFile isolates the test and writes a recorded file apart from the shared one.
func cursorFile(t *testing.T, data string) CursorSource {
	t.Helper()
	setup(t)
	dir := filepath.Join(t.TempDir(), `chime\cursor`) // a backslash, as in setup, for wantPathOnce
	src := CursorSource{Config: filepath.Join(dir, "agent-notifications.json"), RuntimeRoot: filepath.Join(dir, "runtime")}
	write(t, src.Config, data)
	return src
}

func loadCursor(t *testing.T, src CursorSource) CueView {
	t.Helper()
	v, err := LoadCursor(src)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func saveCursor(t *testing.T, src CursorSource, changes ...CueChange) CueView {
	t.Helper()
	v, err := SaveCursor(src, loadCursor(t, src).Revision, changes)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCursorEditsTheRecordedFileOnly(t *testing.T) {
	src := cursorFile(t, `{"schemaVersion":2,"notifications":{"desktop":{"enabled":true,"sound":false}},"agents":{"codex":{"notifications":{"desktop":{"sound":false}}}}}`)
	shared := load(t, "", "")
	before := readFile(t, shared.Path)

	v := loadCursor(t, src)
	want := CueView{Agent: "cursor", Path: src.Config, Revision: v.Revision, DesktopEnabled: true, Events: []Cue{{Status: "agent_stopping", Enabled: true}}}
	if v.Revision == "" || !reflect.DeepEqual(v, want) {
		t.Fatalf("view %+v", v)
	}
	v = saveCursor(t, src, CueChange{Field: "sound", On: true})
	if !v.SystemSound || !v.SoundOverridden || v.DesktopOverridden {
		t.Fatalf("after sound on: %+v", v)
	}
	m := decode(t, readFile(t, src.Config))
	if at(m, "agents", "cursor", "notifications", "desktop", "sound") != true ||
		at(m, "agents", "cursor", "notifications", "desktop", "systemSound") != true {
		t.Fatalf("profile leaves: %v", m)
	}
	if at(m, "notifications", "desktop", "sound") != false || at(m, "notifications", "desktop", "systemSound") != nil ||
		at(m, "agents", "codex", "notifications", "desktop", "sound") != false {
		t.Fatalf("other settings changed: %v", m)
	}
	if !bytes.Equal(readFile(t, shared.Path), before) {
		t.Fatal("shared file changed")
	}
}

func TestCursorSwitchRules(t *testing.T) {
	src := cursorFile(t, `{"schemaVersion":2,"statuses":{"agent_stopping":{"enabled":false,"desktop":{"enabled":false}}}}`)
	if v := loadCursor(t, src); v.Events[0].Enabled || v.Events[0].Overridden {
		t.Fatalf("initial %+v", v)
	}
	v := saveCursor(t, src, CueChange{Status: "agent_stopping", Field: "enabled", On: true})
	if !v.Events[0].Enabled || !v.Events[0].Overridden {
		t.Fatalf("event on: %+v", v)
	}
	m := decode(t, readFile(t, src.Config))
	if at(m, "agents", "cursor", "statuses", "agent_stopping", "enabled") != true ||
		at(m, "agents", "cursor", "statuses", "agent_stopping", "desktop", "enabled") != true ||
		at(m, "statuses", "agent_stopping", "enabled") != false {
		t.Fatalf("event leaves: %v", m)
	}
	v = saveCursor(t, src, CueChange{Status: "agent_stopping", Field: "enabled"}, CueChange{Field: "enabled"})
	if v.Events[0].Enabled || v.DesktopEnabled || !v.DesktopOverridden {
		t.Fatalf("off: %+v", v)
	}
	m = decode(t, readFile(t, src.Config))
	if at(m, "agents", "cursor", "statuses", "agent_stopping", "enabled") != false ||
		at(m, "agents", "cursor", "notifications", "desktop", "enabled") != false ||
		at(m, "notifications") != nil {
		t.Fatalf("off leaves: %v", m)
	}
	v = saveCursor(t, src, CueChange{Status: "agent_stopping", Field: "enabled", Inherit: true}, CueChange{Field: "enabled", Inherit: true})
	if v.Events[0].Overridden || v.DesktopOverridden || v.Events[0].Enabled || !v.DesktopEnabled {
		t.Fatalf("inherited: %+v", v)
	}
	m = decode(t, readFile(t, src.Config))
	if at(m, "agents", "cursor", "statuses", "agent_stopping", "enabled") != nil ||
		at(m, "agents", "cursor", "statuses", "agent_stopping", "desktop", "enabled") != nil ||
		at(m, "agents", "cursor", "notifications", "desktop", "enabled") != nil {
		t.Fatalf("leaves left: %v", m)
	}
}

// encoding/json reads known field names in any case, so the flags must too.
func TestCursorOverriddenByAnySoundLeaf(t *testing.T) {
	src := cursorFile(t, `{"schemaVersion":2,"agents":{"cursor":{"notifications":{"desktop":{"SystemSound":false}},"statuses":{"agent_stopping":{"title":"x"}}}}}`)
	v := loadCursor(t, src)
	// A title is not a switch: "Use default" could not clear it.
	if !v.SoundOverridden || v.DesktopOverridden || v.Events[0].Overridden {
		t.Fatalf("flags %+v", v)
	}
}

func TestCursorInherit(t *testing.T) {
	src := cursorFile(t, plainCursor)
	saveCursor(t, src, CueChange{Field: "sound", On: true})
	v := saveCursor(t, src, CueChange{Field: "sound", Inherit: true})
	if v.SoundOverridden || v.SystemSound {
		t.Fatalf("view %+v", v)
	}
	m := decode(t, readFile(t, src.Config))
	if at(m, "agents", "cursor", "notifications", "desktop", "sound") != nil ||
		at(m, "agents", "cursor", "notifications", "desktop", "systemSound") != nil {
		t.Fatalf("leaves left: %v", m)
	}
}

func TestCursorRefusesUnknownSwitches(t *testing.T) {
	src := cursorFile(t, plainCursor)
	rev := loadCursor(t, src).Revision
	for _, c := range []CueChange{
		{Status: "question", Field: "enabled", On: true},
		{Status: "question", Field: "enabled", Inherit: true},
		{Status: "agent_stopping", Field: "sound", Inherit: true},
		{Field: "volume", Inherit: true},
	} {
		if _, err := SaveCursor(src, rev, []CueChange{c}); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	if string(readFile(t, src.Config)) != plainCursor {
		t.Fatal("file changed")
	}
}

func TestCursorSchemaUpgradeKeepsVolume(t *testing.T) {
	src := cursorFile(t, `{"schemaVersion":1,"notifications":{"desktop":{"enabled":true,"sound":false,"volume":0}}}`)
	// A schema 1 file has no profile to inherit from, so nothing is written.
	saveCursor(t, src, CueChange{Field: "sound", Inherit: true})
	if m := decode(t, readFile(t, src.Config)); at(m, "schemaVersion") != json.Number("1") {
		t.Fatalf("inherit upgraded: %v", m)
	}
	saveCursor(t, src, CueChange{Field: "sound", On: true})
	m := decode(t, readFile(t, src.Config))
	if at(m, "schemaVersion") != json.Number("2") || at(m, "notifications", "desktop", "volume") != json.Number("1") {
		t.Fatalf("upgrade: %v", m)
	}
}

func TestCursorSchemaRefusalIsExplained(t *testing.T) {
	data := `{"schemaVersion":1,"notifications":{"webhook":{"enabled":true,"url":"https://example.com","preset":""}}}`
	src := cursorFile(t, data)
	_, err := SaveCursor(src, loadCursor(t, src).Revision, []CueChange{{Field: "enabled"}})
	wantCode(t, err, config.ConfigInvalid)
	wantPathOnce(t, err, src.Config)
	if !bytes.Contains([]byte(err.Error()), []byte("notifications.webhook.preset")) || string(readFile(t, src.Config)) != data {
		t.Fatalf("error %v", err)
	}
}

func TestCursorStaleRevisionWritesNothing(t *testing.T) {
	src := cursorFile(t, plainCursor)
	rev := loadCursor(t, src).Revision
	outside := `{"schemaVersion":2,"notifications":{"desktop":{"enabled":false}}}`
	write(t, src.Config, outside)
	_, err := SaveCursor(src, rev, []CueChange{{Field: "sound", On: true}})
	wantCode(t, err, config.ConfigConflict)
	wantPathOnce(t, err, src.Config)
	if string(readFile(t, src.Config)) != outside {
		t.Fatal("outside edit lost")
	}
}

func TestCursorMissingFileIsNotCreated(t *testing.T) {
	src := cursorFile(t, plainCursor)
	rev := loadCursor(t, src).Revision
	if err := os.Remove(src.Config); err != nil {
		t.Fatal(err)
	}
	_, err := LoadCursor(src)
	wantCode(t, err, config.ConfigMissing)
	_, err = SaveCursor(src, rev, []CueChange{{Field: "sound", On: true}})
	wantCode(t, err, config.ConfigMissing)
	if _, err := os.Stat(src.Config); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file created: %v", err)
	}
}

func TestCursorSavesKeepTenBackups(t *testing.T) {
	src := cursorFile(t, plainCursor)
	for i := range 12 {
		saveCursor(t, src, CueChange{Field: "enabled", On: i%2 == 1})
	}
	if n := len(backups(t, src.Config)); n != 10 {
		t.Fatalf("%d backups after 12 saves, want 10", n)
	}
}

// Conflicting Cursor profiles leave Config empty; that must not mean the shared file.
func TestCursorWithoutAFileNeverUsesTheSharedOne(t *testing.T) {
	setup(t)
	shared := load(t, "", "")
	before := readFile(t, shared.Path)
	_, err := LoadCursor(CursorSource{})
	wantCode(t, err, config.ConfigOverrideInvalid)
	_, err = SaveCursor(CursorSource{}, shared.Revision, []CueChange{{Field: "sound", On: true}})
	wantCode(t, err, config.ConfigOverrideInvalid)
	if !bytes.Equal(readFile(t, shared.Path), before) {
		t.Fatal("shared file changed")
	}
}

// A refused schema upgrade of Cursor's file never advises saving for all agents: that edits another file.
func TestCursorUpgradeRefusalNamesOnlyItsFile(t *testing.T) {
	file := func(pad int) string { return `{"pad":"` + strings.Repeat("x", pad) + `"}` }
	src := cursorFile(t, file(config.MaxDocumentBytes-len(file(0))-10))
	before := readFile(t, src.Config)
	_, err := SaveCursor(src, loadCursor(t, src).Revision, []CueChange{{Field: "enabled"}})
	wantCode(t, err, config.ConfigInvalid)
	if !strings.HasPrefix(err.Error(), "per-agent settings need settings schema 2, which refuses this file as it is: fix the file: ") {
		t.Fatalf("advice: %v", err)
	}
	wantPathOnce(t, err, src.Config)
	if !bytes.Equal(before, readFile(t, src.Config)) {
		t.Fatal("file rewritten")
	}
}
