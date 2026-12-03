package config

import (
	"encoding/json"
	"testing"
)

// The agent screens edit these leaves; opencode_error has no default status entry.
func TestObserverCueLeavesAreEditable(t *testing.T) {
	d, err := ParseDocument([]byte(`{"schemaVersion":1,"notifications":{"desktop":{"enabled":true,"sound":false}}}`), "/x/agent-notifications.json", true)
	if err != nil {
		t.Fatal(err)
	}
	next, err := ApplyRawEdits(d, Edits{Set: map[string]json.RawMessage{
		"/statuses/opencode_error/enabled":   json.RawMessage("false"),
		"/notifications/desktop/sound":       json.RawMessage("true"),
		"/notifications/desktop/systemSound": json.RawMessage("true"),
	}}, ValidationAssets(""))
	if err != nil {
		t.Fatal(err)
	}
	assets := ValidationAssets("")
	assets.Agent = AgentOpenCode
	cfg, err := next.Effective(assets)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsSystemSoundEnabled() {
		t.Fatal("system sound edit not effective")
	}
	if cfg.IsStatusEnabled("opencode_error") {
		t.Fatal("opencode_error edit not effective")
	}
	if !cfg.IsStatusEnabled("question") {
		t.Fatal("question must stay enabled")
	}
}
