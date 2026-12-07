package main

import (
	"testing"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/internal/testenv"
)

// Gemini CLI, Cursor CLI and OpenCode obey none of the Delivery settings.
func TestLoadDeliveryRefusesAgentsWithoutSettings(t *testing.T) {
	testenv.Set(t, t.TempDir())
	app := &App{controlRoot: t.TempDir(), installs: []engine.Install{}}
	for _, agent := range []string{"gemini", "cursor", "opencode"} {
		if _, err := app.LoadDelivery(agent); err == nil {
			t.Errorf("LoadDelivery(%q) succeeded", agent)
		}
		if _, err := app.SaveDelivery(agent, "any", nil); err == nil {
			t.Errorf("SaveDelivery(%q) succeeded", agent)
		}
	}
}
