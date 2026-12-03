package main

import (
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/testenv"
)

func TestImportsEngineConfig(t *testing.T) {
	testenv.Set(t, t.TempDir())
	selection, err := config.Resolve(config.SnapshotEnv())
	if err != nil {
		t.Fatal(err)
	}
	if selection.Path == "" {
		t.Fatal("empty config path")
	}
}
