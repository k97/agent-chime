package config

import (
	"encoding/json"
	"testing"
)

func TestAntigravityProfileAcceptsEditsAndOverrides(t *testing.T) {
	d := agentTestDoc(t, `{"schemaVersion":2}`)
	next, err := ApplyRawEdits(d, Edits{AllowAgents: true, Set: map[string]json.RawMessage{
		"/agents/antigravity/statuses/task_complete/desktop/enabled": json.RawMessage(`false`),
	}}, ValidationAssets(""))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := next.Effective(AssetContext{Agent: AgentAntigravity})
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Statuses["task_complete"].Desktop; got == nil || got.Enabled == nil || *got.Enabled {
		t.Fatalf("antigravity override not applied: %+v", got)
	}
	other, err := next.Effective(AssetContext{Agent: AgentGemini})
	if err != nil {
		t.Fatal(err)
	}
	if got := other.Statuses["task_complete"].Desktop; got != nil && got.Enabled != nil && !*got.Enabled {
		t.Fatal("override leaked to gemini")
	}
}
