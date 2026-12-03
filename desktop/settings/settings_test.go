package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/testenv"
)

// setup isolates the test and returns the canonical settings path.
func setup(t *testing.T) string {
	t.Helper()
	// A backslash in the home path makes %q-quoted paths differ from the raw path
	// on every OS, as Windows paths always do.
	testenv.Set(t, filepath.Join(t.TempDir(), `chime\home`))
	s, err := config.Resolve(config.SnapshotEnv())
	if err != nil {
		t.Fatal(err)
	}
	return s.Path
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func decode(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

// at follows exact keys through decoded JSON.
func at(m map[string]any, keys ...string) any {
	var v any = m
	for _, k := range keys {
		o, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = o[k]
	}
	return v
}

func load(t *testing.T, root, agent string) View {
	t.Helper()
	v, err := Load(root, agent)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func save(t *testing.T, root, agent string, changes ...Change) View {
	t.Helper()
	v, err := Save(root, agent, load(t, root, agent).Revision, changes)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func event(t *testing.T, v View, status string) Event {
	t.Helper()
	for _, e := range v.Events {
		if e.Status == status {
			return e
		}
	}
	t.Fatalf("no event %q in %+v", status, v.Events)
	return Event{}
}

func set(status, field, value string) Change {
	return Change{Status: status, Field: field, Value: json.RawMessage(value)}
}

func wantCode(t *testing.T, err error, code config.Code) {
	t.Helper()
	var ce *config.Error
	if !errors.As(err, &ce) || ce.Code != code {
		t.Fatalf("want %s, got %v", code, err)
	}
}

func TestLoadCreatesAndListsEvents(t *testing.T) {
	path := setup(t)
	v := load(t, "", "")
	if v.Path != path || v.Revision == "" || v.Source == "" {
		t.Fatalf("view %+v, want path %s", v, path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("settings file not created: %v", err)
	}
	if len(v.Events) != 8 || len(Events("")) != 8 {
		t.Fatalf("all agents: %d events", len(v.Events))
	}
	if n := len(load(t, "", "codex").Events); n != 6 {
		t.Fatalf("codex: %d events", n)
	}
	if !v.DesktopEnabled || !v.SoundEnabled || v.Volume != 1 {
		t.Fatalf("defaults %+v", v)
	}
}

func TestSaveWritesOnlyThatLeaf(t *testing.T) {
	path := setup(t)
	load(t, "", "")
	before := decode(t, readFile(t, path))
	before["future"] = map[string]any{"keep": json.Number("1")}
	b, _ := json.Marshal(before)
	write(t, path, string(b))
	save(t, "", "", set("question", "sound", `"/tmp/q.mp3"`))
	after := decode(t, readFile(t, path))
	if at(after, "statuses", "question", "sound") != "/tmp/q.mp3" {
		t.Fatalf("sound not written: %v", after["statuses"])
	}
	at(after, "statuses", "question").(map[string]any)["sound"] = at(before, "statuses", "question", "sound")
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("more than one leaf changed:\nbefore %v\nafter  %v", before, after)
	}
}

func TestSaveRawPath(t *testing.T) {
	path := setup(t)
	const raw = "${AGENT_NOTIFICATIONS_ROOT}/sounds/error.mp3"
	v := save(t, t.TempDir(), "", set("question", "sound", `"`+raw+`"`))
	if got := event(t, v, "question").Sound; got != raw {
		t.Fatalf("returned %q", got)
	}
	if got := at(decode(t, readFile(t, path)), "statuses", "question", "sound"); got != raw {
		t.Fatalf("stored %q", got)
	}
}

func TestAgentOverride(t *testing.T) {
	path := setup(t)
	all, claude := load(t, "", ""), load(t, "", "claude")
	v := save(t, "", "codex", set("question", "sound", `"/tmp/codex.mp3"`))
	if e := event(t, v, "question"); !e.Overridden || e.Sound != "/tmp/codex.mp3" {
		t.Fatalf("codex %+v", e)
	}
	if event(t, v, "task_complete").Overridden {
		t.Fatal("untouched event shown as overridden")
	}
	stored := decode(t, readFile(t, path))
	if stored["schemaVersion"] != json.Number("2") {
		t.Fatalf("schema %v", stored["schemaVersion"])
	}
	for _, before := range []View{all, claude} {
		after := load(t, "", before.Agent)
		if !reflect.DeepEqual(before.Events, after.Events) || after.Volume != before.Volume {
			t.Fatalf("agent %q changed:\n%+v\n%+v", before.Agent, before.Events, after.Events)
		}
	}
}

func TestInheritRemovesOverride(t *testing.T) {
	path := setup(t)
	save(t, "", "codex", set("question", "sound", `"/tmp/codex.mp3"`))
	v := save(t, "", "codex", Change{Status: "question", Field: "sound", Inherit: true})
	e := event(t, v, "question")
	if e.Overridden || e.Sound != event(t, load(t, "", ""), "question").Sound {
		t.Fatalf("after inherit %+v", e)
	}
	// The engine leaves the emptied object behind; it must not count as an override.
	if q, ok := at(decode(t, readFile(t, path)), "agents", "codex", "statuses", "question").(map[string]any); !ok || len(q) != 0 {
		t.Fatalf("expected an empty leftover object, got %v", q)
	}
}

func TestUpgradeKeepsVolumeZeroMeaning(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"desktop":{"volume":0}}}`)
	if v := load(t, "", ""); v.Volume != 1 {
		t.Fatalf("schema 1 volume 0 reads %v", v.Volume)
	}
	save(t, "", "codex", set("question", "title", `"Codex asks"`))
	stored := decode(t, readFile(t, path))
	if at(stored, "notifications", "desktop", "volume") != json.Number("1") {
		t.Fatalf("global volume %v", at(stored, "notifications", "desktop", "volume"))
	}
	for _, agent := range []string{"", "claude", "codex"} {
		if v := load(t, "", agent); v.Volume != 1 || !v.SoundEnabled {
			t.Fatalf("agent %q volume %v sound %v", agent, v.Volume, v.SoundEnabled)
		}
	}
}

func TestStaleRevision(t *testing.T) {
	path := setup(t)
	v := load(t, "", "")
	write(t, path, `{"notifications":{"desktop":{"volume":0.5}}}`)
	edited := readFile(t, path)
	_, err := Save("", "", v.Revision, []Change{set("question", "title", `"x"`)})
	wantCode(t, err, config.ConfigConflict)
	if !bytes.Equal(edited, readFile(t, path)) {
		t.Fatal("file rewritten")
	}
}

func TestInvalidFile(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":`)
	_, err := Load("", "")
	if err == nil {
		t.Fatal("invalid file loaded")
	}
	wantPathOnce(t, err, path)
	wantCode(t, err, config.ConfigInvalid)
	if string(readFile(t, path)) != `{"notifications":` {
		t.Fatal("file rewritten")
	}
}

func TestSoundMissing(t *testing.T) {
	setup(t)
	gone := filepath.Join(t.TempDir(), "gone.mp3")
	v := save(t, "", "", set("question", "sound", mustJSON(gone)))
	if !event(t, v, "question").SoundMissing {
		t.Fatal("missing file not flagged")
	}
	// With no bundle root, a placeholder path cannot be checked.
	if event(t, v, "task_complete").SoundMissing {
		t.Fatal("placeholder path flagged without a root")
	}
	root := t.TempDir()
	if !event(t, load(t, root, ""), "task_complete").SoundMissing {
		t.Fatal("placeholder path missing under root not flagged")
	}
}

func TestVolumeZeroTurnsSoundOff(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"desktop":{"sound":true,"volume":0.6}}}`)
	v := save(t, "", "", set("", "volume", `0`))
	if v.SoundEnabled || v.Volume != 0.6 {
		t.Fatalf("view %+v", v)
	}
	stored := decode(t, readFile(t, path))
	if at(stored, "notifications", "desktop", "volume") != json.Number("0.6") || at(stored, "notifications", "desktop", "sound") != false {
		t.Fatalf("stored %v", stored)
	}
	if _, ok := stored["schemaVersion"]; ok {
		t.Fatal("all-agents save upgraded the schema")
	}
}

func TestVolumeAboveZeroTurnsSoundOn(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"desktop":{"sound":false,"volume":0.6}}}`)
	v := save(t, "", "", set("", "volume", `0.4`))
	if !v.SoundEnabled || v.Volume != 0.4 {
		t.Fatalf("view %+v", v)
	}
	for _, bad := range []string{`"loud"`, `null`, ``} {
		if _, err := Save("", "", v.Revision, []Change{set("", "volume", bad)}); err == nil {
			t.Fatalf("volume %q accepted", bad)
		}
	}
	if after := load(t, "", ""); !after.SoundEnabled || after.Volume != 0.4 {
		t.Fatalf("refused volume changed settings: %+v", after)
	}
}

func TestUnsetWebhookEnvStillLoadsAndSaves(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"webhook":{"enabled":true,"preset":"custom","url":"${UNSET_CHIME_URL}"}}}`)
	save(t, "", "", set("question", "title", `"x"`))
	if got := at(decode(t, readFile(t, path)), "notifications", "webhook", "url"); got != "${UNSET_CHIME_URL}" {
		t.Fatalf("url %v", got)
	}
}

func TestUnimportedBundleSettingsRefused(t *testing.T) {
	path := setup(t)
	root := t.TempDir()
	write(t, filepath.Join(root, "config", "config.json"), `{"notifications":{"desktop":{"volume":0.3}}}`)
	_, err := Load(root, "")
	wantCode(t, err, config.ConfigLegacyImportRequired)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("settings file created: %v", err)
	}
}

func TestDesktopOverrideShownAndInherited(t *testing.T) {
	path := setup(t)
	v := save(t, "", "codex", set("", "volume", `0.3`))
	if !v.DesktopOverridden["volume"] || v.DesktopOverridden["sound"] || v.Volume != 0.3 {
		t.Fatalf("view %+v", v)
	}
	if all := load(t, "", ""); all.Volume != 1 || all.DesktopOverridden["volume"] {
		t.Fatalf("all agents %+v", all)
	}
	v = save(t, "", "codex", Change{Field: "volume", Inherit: true})
	if v.DesktopOverridden["volume"] || v.Volume != 1 {
		t.Fatalf("after inherit %+v", v)
	}
	if d, ok := at(decode(t, readFile(t, path)), "agents", "codex", "notifications", "desktop").(map[string]any); !ok || len(d) != 0 {
		t.Fatalf("expected an empty leftover object, got %v", d)
	}
}

func TestTemplatePathsUnchanged(t *testing.T) {
	setup(t)
	const raw = "${CLAUDE_PLUGIN_ROOT}/sounds/question.mp3"
	v := load(t, t.TempDir(), "")
	if got := event(t, v, "question").Sound; got != raw {
		t.Fatalf("got %q", got)
	}
	if got := event(t, load(t, t.TempDir(), "codex"), "question").Sound; got != raw {
		t.Fatalf("codex got %q", got)
	}
}

func TestUpgradeRefusedByEmptyWebhookField(t *testing.T) {
	for _, field := range []string{"preset", "format"} {
		t.Run(field, func(t *testing.T) {
			path := setup(t)
			write(t, path, `{"notifications":{"webhook":{"enabled":true,"url":"https://example.test","`+field+`":""}}}`)
			before := readFile(t, path)
			_, err := Save("", "codex", load(t, "", "codex").Revision, []Change{set("question", "title", `"x"`)})
			wantCode(t, err, config.ConfigInvalid)
			if !strings.Contains(err.Error(), "webhook") || !strings.Contains(err.Error(), field) {
				t.Fatalf("error does not explain the block: %v", err)
			}
			if !bytes.Equal(before, readFile(t, path)) {
				t.Fatal("file rewritten")
			}
			// The same edit for all agents needs no upgrade and still works.
			save(t, "", "", set("question", "title", `"x"`))
		})
	}
}

// A schema 1 file just under the size limit has no room for "schemaVersion": 2.
func TestUpgradeRefusedByFileAsItIs(t *testing.T) {
	path := setup(t)
	file := func(pad int) string {
		return "{\n  \"pad\": \"" + strings.Repeat("x", pad) + "\",\n  \"statuses\": {\n    \"question\": {\n      \"title\": \"a\"\n    }\n  }\n}\n"
	}
	write(t, path, file(config.MaxDocumentBytes-len(file(0))-10))
	before := readFile(t, path)
	change := []Change{set("question", "title", `"b"`)} // same length: only the upgrade grows the file
	_, err := Save("", "codex", load(t, "", "codex").Revision, change)
	wantCode(t, err, config.ConfigInvalid)
	if !strings.HasPrefix(err.Error(), "per-agent settings need settings schema 2, which refuses this file as it is: ") {
		t.Fatalf("error does not explain the block: %v", err)
	}
	wantPathOnce(t, err, path)
	if !bytes.Equal(before, readFile(t, path)) {
		t.Fatal("file rewritten")
	}
	// The advice holds: the same edit for all agents works.
	save(t, "", "", change...)
}

func TestRejectsUnknownChanges(t *testing.T) {
	setup(t)
	rev := load(t, "", "codex").Revision
	for _, c := range []Change{
		set("question", "volume", `0.5`),
		set("review_complete", "sound", `"x"`), // Codex has no review event
		set("", "title", `"x"`),
		set("question", "appIcon", `"x"`),
	} {
		if _, err := Save("", "codex", rev, []Change{c}); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	if _, err := Save("", "", rev, []Change{{Status: "question", Field: "sound", Inherit: true}}); err == nil {
		t.Error("inherit accepted for all agents")
	}
	if _, err := Load("", "opencode"); err == nil {
		t.Error("unsupported agent accepted")
	}
}

func mustJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// backups lists the file's backups (no Glob: setup's backslash is a pattern escape).
func backups(t *testing.T, path string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), filepath.Base(path)+".backup-") {
			names = append(names, e.Name())
		}
	}
	return names
}

// wantPathOnce checks the raw path appears exactly once and never %q-escaped
// (setup puts a backslash in every path, so the two spellings differ).
func wantPathOnce(t *testing.T, err error, path string) {
	t.Helper()
	msg := err.Error()
	if strings.Count(msg, path) != 1 || strings.Contains(msg, strings.ReplaceAll(path, `\`, `\\`)) {
		t.Fatalf("want %s once and unescaped in: %s", path, msg)
	}
}

func TestSavesKeepTenBackups(t *testing.T) {
	path := setup(t)
	for i := 0; i < 12; i++ {
		save(t, "", "", set("question", "title", mustJSON(strings.Repeat("q", i+1))))
	}
	if n := len(backups(t, path)); n != 10 {
		t.Fatalf("%d backups after 12 saves, want 10", n)
	}
}

func TestStaleRevisionRefusedByApplyEdits(t *testing.T) {
	path := setup(t)
	v := load(t, "", "")
	before := len(backups(t, path))
	const edited = `{"notifications":{"desktop":{"volume":0.5}}}`
	real := applyEdits
	t.Cleanup(func() { applyEdits = real })
	// The file changes after Save's own revision check passed.
	applyEdits = func(ctx context.Context, r config.EditRequest) (config.Result, error) {
		write(t, path, edited)
		return real(ctx, r)
	}
	_, err := Save("", "", v.Revision, []Change{set("question", "title", `"x"`)})
	wantCode(t, err, config.ConfigConflict)
	if string(readFile(t, path)) != edited || len(backups(t, path)) != before {
		t.Fatal("stale save wrote the file or a backup")
	}
}

func TestNullValuesRefused(t *testing.T) {
	path := setup(t)
	v := load(t, "", "codex")
	before := readFile(t, path)
	for _, c := range []Change{
		set("", "enabled", `null`), set("", "sound", ` null `), set("", "volume", `null`),
		set("question", "enabled", `null`), set("question", "sound", `null`), set("question", "title", `null`),
	} {
		for _, agent := range []string{"", "codex"} {
			if _, err := Save("", agent, v.Revision, []Change{c}); err == nil {
				t.Errorf("agent %q accepted %+v", agent, c)
			}
		}
	}
	if !bytes.Equal(before, readFile(t, path)) {
		t.Fatal("refused null changed the file")
	}
}

func TestCaseVariantsShowWhatTheEngineUses(t *testing.T) {
	path := setup(t)
	write(t, path, `{}`)
	fallback := event(t, load(t, "", ""), "question").Sound
	for _, c := range []struct{ file, sound, title string }{
		// A later status object replaces an earlier one whole.
		{`{"statuses":{"question":{"sound":"/a.mp3","title":"A"}},"Statuses":{"question":{"title":"X"}}}`, fallback, "X"},
		{`{"Statuses":{"question":{"title":"X"}},"statuses":{"question":{"sound":"/a.mp3","title":"A"}}}`, "/a.mp3", "A"},
		// The last spelling of a field wins, exact or not.
		{`{"statuses":{"question":{"sound":"/a.mp3","Sound":"/b.mp3"}}}`, "/b.mp3", ""},
		{`{"statuses":{"question":{"Sound":"/b.mp3","sound":"/a.mp3"}}}`, "/a.mp3", ""},
		{`{"statuses":{"question":{"Sound":"/a.mp3","SOUND":"/b.mp3"}}}`, "/b.mp3", ""},
	} {
		write(t, path, c.file)
		for i := 0; i < 20; i++ {
			e := event(t, load(t, "", ""), "question")
			if e.Sound != c.sound || (c.title != "" && e.Title != c.title) {
				t.Fatalf("%s: got sound %q title %q, want %q %q", c.file, e.Sound, e.Title, c.sound, c.title)
			}
		}
	}
}

func TestCaseDuplicatesExplainRefusal(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"desktop":{"volume":0.5,"Volume":0.5}}}`)
	before := readFile(t, path)
	for _, agent := range []string{"", "codex"} {
		_, err := Save("", agent, load(t, "", agent).Revision, []Change{set("question", "title", `"x"`)})
		wantCode(t, err, config.ConfigInvalid)
		if !strings.Contains(err.Error(), "differ only in case") || !strings.Contains(err.Error(), "volume") {
			t.Fatalf("agent %q: error does not explain the block: %v", agent, err)
		}
		wantPathOnce(t, err, path)
	}
	if !bytes.Equal(before, readFile(t, path)) {
		t.Fatal("file rewritten")
	}
}

func TestDesktopLeafDrivesEventSwitch(t *testing.T) {
	path := setup(t)
	write(t, path, `{"statuses":{"question":{"desktop":{"enabled":false}},"plan_ready":{"enabled":false,"desktop":{"enabled":false}}}}`)
	if e := event(t, load(t, "", ""), "question"); e.Enabled {
		t.Fatalf("desktop.enabled=false shown on: %+v", e)
	}
	v := save(t, "", "", set("question", "enabled", `true`), set("plan_ready", "enabled", `true`))
	if !event(t, v, "question").Enabled || !event(t, v, "plan_ready").Enabled {
		t.Fatalf("switched on but shown off: %+v", v.Events)
	}
	stored := decode(t, readFile(t, path))
	if at(stored, "statuses", "question", "desktop", "enabled") != true || at(stored, "statuses", "question", "enabled") != nil {
		t.Fatalf("question: want only desktop.enabled set, got %v", at(stored, "statuses", "question"))
	}
	if at(stored, "statuses", "plan_ready", "desktop", "enabled") != true || at(stored, "statuses", "plan_ready", "enabled") != true {
		t.Fatalf("plan_ready: %v", at(stored, "statuses", "plan_ready"))
	}
}

func TestAgentDesktopLeafOverrideAndInherit(t *testing.T) {
	path := setup(t)
	write(t, path, `{"statuses":{"question":{"desktop":{"enabled":false}}}}`)
	v := save(t, "", "codex", set("question", "enabled", `true`))
	if e := event(t, v, "question"); !e.Enabled || !e.Overridden {
		t.Fatalf("codex after on: %+v", e)
	}
	stored := decode(t, readFile(t, path))
	if at(stored, "agents", "codex", "statuses", "question", "desktop", "enabled") != true ||
		at(stored, "agents", "codex", "statuses", "question", "enabled") != nil ||
		at(stored, "statuses", "question", "desktop", "enabled") != false {
		t.Fatalf("stored %v", stored)
	}
	if event(t, load(t, "", ""), "question").Enabled {
		t.Fatal("agent switch changed all agents")
	}
	v = save(t, "", "codex", Change{Status: "question", Field: "enabled", Inherit: true})
	if e := event(t, v, "question"); e.Enabled || e.Overridden {
		t.Fatalf("codex after inherit: %+v", e)
	}
}
