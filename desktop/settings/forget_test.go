package settings

import (
	"bytes"
	"os"
	"testing"
)

const forgetFile = `{"schemaVersion":2,"agents":{` +
	`"codex":{"notifications":{"desktop":{"volume":0.5}},"statuses":{"Stop":{"sound":"/nowhere/gone.mp3"}}},` +
	`"claude":{"notifications":{"desktop":{"sound":false}}}}}`

func TestForgetClearsAgentLeaves(t *testing.T) {
	path := setup(t)
	write(t, path, forgetFile)
	before := load(t, "", "codex")
	// root "" validates against the bundled sounds only; the codex leaf above names a sound that is not there.
	if err := Forget("", "codex"); err != nil {
		t.Fatal(err)
	}
	m := decode(t, readFile(t, path))
	for _, leaf := range [][]string{{"notifications", "desktop", "volume"}, {"statuses", "Stop", "sound"}} {
		if at(m, append([]string{"agents", "codex"}, leaf...)...) != nil {
			t.Fatalf("codex leaf %v remains: %v", leaf, m)
		}
	}
	if at(m, "agents", "claude", "notifications", "desktop", "sound") != false {
		t.Fatalf("claude changed: %v", m)
	}
	if after := load(t, "", "codex"); after.Revision == before.Revision {
		t.Fatal("revision did not advance")
	}
	// Nothing left: a second call, an agent without a profile and one outside the editor's list write nothing.
	snapshot := readFile(t, path)
	for _, agent := range []string{"codex", "gemini", "opencode"} {
		if err := Forget("", agent); err != nil {
			t.Fatalf("Forget(%s) = %v", agent, err)
		}
	}
	if !bytes.Equal(snapshot, readFile(t, path)) {
		t.Fatal("a call without leaves wrote the file")
	}
}

func TestForgetNoLeavesNoWrite(t *testing.T) {
	path := setup(t)
	if err := Forget("", "codex"); err != nil { // no file at all
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("Forget created the file")
	}
	const empty = `{"schemaVersion":2,"agents":{"codex":{}}}`
	write(t, path, empty)
	if err := Forget("", "codex"); err != nil || string(readFile(t, path)) != empty {
		t.Fatalf("Forget = %v, file %s", err, readFile(t, path))
	}
}

func TestForgetUnknownKeyFailsWithoutWriting(t *testing.T) {
	path := setup(t)
	const file = `{"schemaVersion":2,"agents":{"codex":{"mystery":{"x":1}}}}`
	write(t, path, file)
	if err := Forget("", "codex"); err == nil {
		t.Fatalf("Forget = %v", err)
	}
	if string(readFile(t, path)) != file {
		t.Fatal("a refused edit wrote the file")
	}
}
