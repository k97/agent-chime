package settings

import (
	"context"

	"github.com/777genius/agent-notifications/internal/config"
)

// Gemini's and Antigravity's hooks record no settings file: their engine, in
// runtimeRoot, reads the shared one (config.LoadForAgentQuiet) with that folder
// as the legacy source. The app edits only the agents.<agent> profile there.

// LoadGemini returns the switches agent ("gemini" or "antigravity") follows,
// creating a missing shared file as Load does.
func LoadGemini(agent, runtimeRoot string) (_ CueView, err error) {
	defer func() { err = readable(err) }()
	_, legacy := config.ConsumerContext(runtimeRoot)
	if _, err := config.EnsureInitialized(context.Background(), config.InitRequest{Env: config.SnapshotEnv(), Assets: config.ValidationAssets(runtimeRoot), Legacy: legacy}); err != nil {
		return CueView{}, err
	}
	v, _, _, err := readCues(agent, config.SnapshotEnv(), "", runtimeRoot)
	return v, err
}

// SaveGemini applies changes for agent to the shared file read at revision, as SaveCursor does.
func SaveGemini(agent, runtimeRoot, revision string, changes []CueChange) (CueView, error) {
	return saveCues(agent, config.SnapshotEnv(), "", runtimeRoot, revision, changes)
}
