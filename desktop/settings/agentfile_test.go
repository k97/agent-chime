package settings

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
)

// piFiles isolates the test and writes the shared file and Pi's recorded one, which differ.
func piFiles(t *testing.T) (shared, file, root string) {
	t.Helper()
	shared = setup(t)
	write(t, shared, `{"schemaVersion":2,"notifications":{"desktop":{"volume":0.2}},"statuses":{"question":{"title":"shared"}}}`)
	dir := filepath.Join(t.TempDir(), `chime\pi`)
	file, root = filepath.Join(dir, "agent-notifications.json"), filepath.Join(dir, "runtime")
	write(t, file, `{"schemaVersion":2,"notifications":{"desktop":{"volume":0.7}},"statuses":{"question":{"title":"pi file"}}}`)
	return shared, file, root
}

// resolved is file as the engine's resolver names it: macOS temp dirs are links.
func resolved(t *testing.T, file string) string {
	t.Helper()
	s, err := config.Resolve(fileEnv(file))
	if err != nil {
		t.Fatal(err)
	}
	return s.Path
}

func statuses(v View) (found []string) {
	for _, e := range v.Events {
		found = append(found, e.Status)
	}
	return found
}

func TestPiLoadReadsRecordedFile(t *testing.T) {
	_, file, root := piFiles(t)
	v, err := LoadIn(file, root, "pi")
	if err != nil {
		t.Fatal(err)
	}
	if v.Path != resolved(t, file) || v.Agent != "pi" || v.Volume != 0.7 || event(t, v, "question").Title != "pi file" {
		t.Fatalf("view %+v", v)
	}
	if want := []string{"task_complete", "question", "api_error"}; !reflect.DeepEqual(statuses(v), want) {
		t.Fatalf("events %v", statuses(v))
	}
	// Defaults resolve against Pi's runtime, which here has no sounds.
	if !event(t, v, "task_complete").SoundMissing {
		t.Fatal("sound not checked under Pi's runtime root")
	}
}

func TestPiMissingFileExplainsAndCreatesNothing(t *testing.T) {
	shared := setup(t)
	file := filepath.Join(t.TempDir(), `chime\pi`, "agent-notifications.json")
	want := "Pi has no settings file yet, so it uses the defaults. This app only changes an existing file: " + resolved(t, file) + "."
	if _, err := LoadIn(file, t.TempDir(), "pi"); err == nil || err.Error() != want {
		t.Fatalf("LoadIn: %v", err)
	}
	if _, err := SaveIn(file, t.TempDir(), "pi", "any", []Change{set("", "enabled", "false")}); err == nil || err.Error() != want {
		t.Fatalf("SaveIn: %v", err)
	}
	for _, path := range []string{filepath.Dir(file), shared} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s was created: %v", path, err)
		}
	}
	// An empty recorded path never falls back to the shared file.
	if _, err := LoadIn("", t.TempDir(), "pi"); err == nil {
		t.Fatal("empty path accepted")
	}
}

func TestPiSaveWritesAgentsPi(t *testing.T) {
	shared, file, root := piFiles(t)
	before := readFile(t, shared)
	v, err := LoadIn(file, root, "pi")
	if err != nil {
		t.Fatal(err)
	}
	v, err = SaveIn(file, root, "pi", v.Revision, []Change{set("question", "title", `"asks"`), set("", "volume", "0.5")})
	if err != nil {
		t.Fatal(err)
	}
	if v.Volume != 0.5 || !v.DesktopOverridden["volume"] || event(t, v, "question").Title != "asks" || !event(t, v, "question").Overridden {
		t.Fatalf("view %+v", v)
	}
	m := decode(t, readFile(t, file))
	if at(m, "agents", "pi", "statuses", "question", "title") != "asks" || at(m, "agents", "pi", "notifications", "desktop", "volume") == nil ||
		at(m, "statuses", "question", "title") != "pi file" {
		t.Fatalf("file %v", m)
	}
	if !bytes.Equal(readFile(t, shared), before) {
		t.Fatal("shared file changed")
	}
	_, err = SaveIn(file, root, "pi", "stale", []Change{set("", "enabled", "false")})
	wantCode(t, err, config.ConfigConflict)
}

func TestQoderPackSoundIsMissing(t *testing.T) {
	setup(t)
	root := t.TempDir()
	for _, name := range append([]string{"packs/x/error.mp3"}, qoderCues...) {
		write(t, filepath.Join(root, "sounds", filepath.FromSlash(name)), "x")
	}
	v := load(t, root, "qoder")
	want := []string{"task_complete", "question", "permission_request", "plan_ready", "agent_error", "api_error_overloaded"}
	if !reflect.DeepEqual(statuses(v), want) {
		t.Fatalf("events %v", statuses(v))
	}
	for _, e := range v.Events {
		if e.SoundMissing {
			t.Fatalf("built-in cue flagged: %+v", e)
		}
	}
	for _, sound := range []string{"${AGENT_NOTIFICATIONS_ROOT}/sounds/packs/x/error.mp3", "${CLAUDE_PLUGIN_ROOT}/sounds/other.mp3"} {
		v = save(t, root, "qoder", set("question", "sound", mustJSON(sound)))
		if !event(t, v, "question").SoundMissing {
			t.Errorf("%s not flagged for Qoder", sound)
		}
	}
	// Claude Code plays packs.
	pack := "${AGENT_NOTIFICATIONS_ROOT}/sounds/packs/x/error.mp3"
	if event(t, save(t, root, "claude", set("question", "sound", mustJSON(pack))), "question").SoundMissing {
		t.Fatal("pack flagged for Claude Code")
	}
}
