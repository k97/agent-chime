package qoderinstall

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

func requireQuiet(t *testing.T, r Request, want bool) {
	t.Helper()
	if mcp, quietHook := installedQuietShape(t, r); (mcp != nil) != want || quietHook != want {
		t.Fatalf("quiet pieces: server %s hook %t, want %t", mcp, quietHook, want)
	}
}

func TestQoderFreshInstallWithoutQuietHasNoServer(t *testing.T) {
	r, ctx := fixture(t)
	mustApply(t, ctx, r)
	requireQuiet(t, r, false)
	r.Action, r.Version = Update, "1.49.6"
	mustApply(t, ctx, r)
	requireQuiet(t, r, false)
	if status, err := Inspect(ctx, r); err != nil || status.Status != "installed" {
		t.Fatalf("inspection: %+v %v", status, err)
	}
}

func TestQoderUpdateWithoutFlagKeepsQuiet(t *testing.T) {
	r, ctx := fixture(t)
	r.Quiet = true
	mustApply(t, ctx, r)
	requireQuiet(t, r, true)
	r.Quiet = false
	r.Action, r.Version = Update, "1.49.6"
	mustApply(t, ctx, r)
	requireQuiet(t, r, true)
	r.Action = Install
	mustApply(t, ctx, r)
	requireQuiet(t, r, true)
}

// A pending first install has no package yet, so nothing is kept; in particular
// a project's own .mcp.json in the working directory is not ours.
func TestQoderPendingFreshRetryIgnoresWorkingDirectory(t *testing.T) {
	r, ctx := fixture(t)
	r.Fault = func(point string) error {
		if point == "qoder_runtime_prepared" {
			return fmt.Errorf("TEST interruption")
		}
		return nil
	}
	if err := Apply(ctx, r); err == nil {
		t.Fatal("fault did not interrupt install")
	}
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".mcp.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)
	r.Fault = nil
	mustApply(t, ctx, r)
	requireQuiet(t, r, false)
}

func TestQoderRemoveNoQuietInstall(t *testing.T) {
	r, ctx := fixture(t)
	mustApply(t, ctx, r)
	l, _, err := installruntime.ReadOwnership(r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := readReceipt(r.ControlRoot, l)
	if err != nil {
		t.Fatal(err)
	}
	r.Action = Remove
	mustApply(t, ctx, r)
	if _, err = os.Stat(rec.PackageRoot); !os.IsNotExist(err) {
		t.Fatal("native package survived removal")
	}
	data, err := os.ReadFile(filepath.Join(r.ConfigRoot, "settings.json"))
	if err != nil || !strings.Contains(string(data), "foreign@local") {
		t.Fatalf("foreign settings lost: %s %v", data, err)
	}
}

func TestQoderChatQuietRefusedOnWindows(t *testing.T) {
	r, ctx := fixture(t)
	r.GOOS, r.Quiet = "windows", true
	for _, action := range []Action{Install, Update} {
		r.Action = action
		if err := Apply(ctx, r); err == nil || err.Error() != "chat quiet is not available for Qoder on Windows" {
			t.Fatalf("%s: %v", action, err)
		}
	}
	if _, err := os.Lstat(r.ControlRoot); !os.IsNotExist(err) {
		t.Fatalf("refusal wrote the control root: %v", err)
	}
}
