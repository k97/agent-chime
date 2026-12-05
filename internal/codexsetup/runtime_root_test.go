package codexsetup

import (
	"path/filepath"
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

// The shared runtime root is seeded only into an empty record; the Codex
// consumer always keeps its install directory.
func TestRunRuntimeRootSeedsOnlyAnEmptyRecord(t *testing.T) {
	for _, recorded := range []bool{false, true} {
		bundle := fakeBundle(t)
		home := t.TempDir()
		control := filepath.Join(home, "control")
		shared := filepath.Join(control, "runtime")
		want := shared
		if recorded {
			res, err := Run(Options{CodexHome: home, ControlRoot: control, PluginRoot: bundle})
			if err != nil {
				t.Fatal(err)
			}
			want = res.InstallDir
		}
		res, err := Run(Options{CodexHome: home, ControlRoot: control, PluginRoot: bundle, RuntimeRoot: shared})
		if err != nil {
			t.Fatalf("recorded=%v: %v", recorded, err)
		}
		ledger, _, err := installruntime.ReadOwnership(control)
		if err != nil {
			t.Fatal(err)
		}
		want, _ = installruntime.CanonicalPath(want)
		install, _ := installruntime.CanonicalPath(res.InstallDir)
		if ledger.RuntimeRoot != want {
			t.Errorf("recorded=%v: runtime root %q, want %q", recorded, ledger.RuntimeRoot, want)
		}
		if got := ledger.Consumers["codex:"+res.HooksPath].RuntimeRoot; got != install {
			t.Errorf("recorded=%v: consumer root %q, want install dir %q", recorded, got, install)
		}
	}
}
