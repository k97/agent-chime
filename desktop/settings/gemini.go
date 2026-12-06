package settings

import (
	"context"

	"github.com/777genius/agent-notifications/internal/config"
)

// Gemini's hook records no settings file: its engine, in runtimeRoot, reads the
// shared one (config.LoadForAgentQuiet) with that folder as the legacy source.
// The app edits only its agents.gemini profile there.

// LoadGemini returns the switches Gemini follows, creating a missing shared
// file as Load does.
func LoadGemini(runtimeRoot string) (_ CueView, err error) {
	defer func() { err = readable(err) }()
	_, legacy := config.ConsumerContext(runtimeRoot)
	if _, err := config.EnsureInitialized(context.Background(), config.InitRequest{Env: config.SnapshotEnv(), Assets: config.ValidationAssets(runtimeRoot), Legacy: legacy}); err != nil {
		return CueView{}, err
	}
	v, _, _, err := readCues("gemini", config.SnapshotEnv(), "", runtimeRoot)
	return v, err
}

// SaveGemini applies changes to the shared file read at revision, as SaveCursor does.
func SaveGemini(runtimeRoot, revision string, changes []CueChange) (CueView, error) {
	return saveCues("gemini", config.SnapshotEnv(), "", runtimeRoot, revision, changes)
}
