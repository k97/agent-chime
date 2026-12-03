package installruntime

import (
	"os"
	"testing"
)

// requireNativeLaunchOptIn skips tests that open, execute or register an app bundle:
// each can leave entries in this machine's real LaunchServices database.
func requireNativeLaunchOptIn(t *testing.T) {
	t.Helper()
	if os.Getenv("AGENT_CHIME_NATIVE_LAUNCH_TESTS") != "1" {
		t.Skip("opens, executes or registers an app bundle; set AGENT_CHIME_NATIVE_LAUNCH_TESTS=1")
	}
}
