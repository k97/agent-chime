package config

import (
	"encoding/json"
	"errors"
	"testing"
)

func agentTestDoc(t *testing.T, raw string) Document {
	t.Helper()
	d, err := ParseDocument([]byte(raw), "/test", true)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

const agentSchemaOne = `{"notifications":{"desktop":{"volume":0.5}},"future":1}`

func upgradeEdits() Edits {
	return Edits{Set: map[string]json.RawMessage{
		"/schemaVersion": json.RawMessage(`2`),
		"/agents/codex/notifications/desktop/volume": json.RawMessage(`0.2`),
	}}
}

func agentVolume(t *testing.T, d Document, agent AgentID) float64 {
	t.Helper()
	c, err := d.Effective(AssetContext{Agent: agent})
	if err != nil {
		t.Fatal(err)
	}
	return c.Notifications.Desktop.Volume
}

func assertConfigInvalid(t *testing.T, d Document, edits Edits) {
	t.Helper()
	_, err := ApplyRawEdits(d, edits, ValidationAssets(""))
	var ce *Error
	if !errors.As(err, &ce) || ce.Code != ConfigInvalid {
		t.Errorf("edits %+v: want ConfigInvalid, got %v", edits, err)
	}
}

func TestAllowAgentsUpgradesAndOverrides(t *testing.T) {
	edits := upgradeEdits()
	edits.AllowAgents = true
	next, err := ApplyRawEdits(agentTestDoc(t, agentSchemaOne), edits, ValidationAssets(""))
	if err != nil {
		t.Fatal(err)
	}
	if next.SchemaVersion() != 2 {
		t.Fatalf("schema %d", next.SchemaVersion())
	}
	if codex, claude := agentVolume(t, next, AgentCodex), agentVolume(t, next, AgentClaude); codex != .2 || claude != .5 {
		t.Fatalf("codex %v claude %v", codex, claude)
	}
	if string(next.Raw()["future"]) != "1" {
		t.Fatalf("lost unknown field: %s", next.Bytes())
	}
}

func TestAgentsRejectedWithoutOptIn(t *testing.T) {
	assertConfigInvalid(t, agentTestDoc(t, agentSchemaOne), upgradeEdits())
	// Each edit alone, on a document where only the opt-in is missing.
	d := agentTestDoc(t, `{"schemaVersion":2}`)
	for pointer, value := range upgradeEdits().Set {
		assertConfigInvalid(t, d, Edits{Set: map[string]json.RawMessage{pointer: value}})
	}
}

func TestAllowAgentsRejects(t *testing.T) {
	set := func(pointer, value string) Edits {
		return Edits{AllowAgents: true, Set: map[string]json.RawMessage{pointer: json.RawMessage(value)}}
	}
	remove := func(pointer string) Edits { return Edits{AllowAgents: true, Remove: []string{pointer}} }
	for _, raw := range []string{agentSchemaOne, `{"schemaVersion":2}`} {
		d := agentTestDoc(t, raw)
		for _, edits := range []Edits{
			set("/agents/opencode/notifications/desktop/volume", `0.2`),
			set("/agents/copilot-vscode/notifications/desktop/volume", `0.2`),
			set("/agents/nobody/notifications/desktop/volume", `0.2`),
			remove("/agents/nobody/notifications/desktop/volume"),
			set("/agents", `{}`),
			set("/agents/claude", `{}`),
			remove("/agents/claude"),
			set("/agents/claude/notifications", `{}`),
			set("/agents/claude/notificationz/x", `true`),
			remove("/agents/claude/"),
			set("/agents/claude/notifications/desktop/volume", `null`),
			set("/schemaVersion", `1`),
			set("/schemaVersion", `"2"`),
			set("/schemaVersion/x", `2`),
			remove("/schemaVersion"),
		} {
			assertConfigInvalid(t, d, edits)
		}
	}
}

func TestAgentsNeedSchemaTwo(t *testing.T) {
	assertConfigInvalid(t, agentTestDoc(t, agentSchemaOne), Edits{AllowAgents: true, Set: map[string]json.RawMessage{
		"/agents/codex/notifications/desktop/volume": json.RawMessage(`0.2`),
	}})
}

func TestRemoveOverrideRestoresDefault(t *testing.T) {
	d := agentTestDoc(t, `{"schemaVersion":2,"notifications":{"desktop":{"volume":0.5}},"agents":{"codex":{"notifications":{"desktop":{"volume":0.2}}}}}`)
	next, err := ApplyRawEdits(d, Edits{AllowAgents: true, Remove: []string{"/agents/codex/notifications/desktop/volume"}}, ValidationAssets(""))
	if err != nil {
		t.Fatal(err)
	}
	if got := agentVolume(t, next, AgentCodex); got != .5 {
		t.Fatalf("codex volume %v", got)
	}
}
