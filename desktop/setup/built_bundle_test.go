package setup

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/777genius/agent-notifications/internal/codexsetup"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// CHIME_BUNDLE is the output of build/darwin/engine-bundle.sh. The helper is
// removed from a copy unless a CI runner asks to stage and probe it.
func TestSetUpFromBuiltBundle(t *testing.T) {
	built := os.Getenv("CHIME_BUNDLE")
	if built == "" {
		t.Skip("CHIME_BUNDLE is not set")
	}
	keep := os.Getenv("CI") == "true" && os.Getenv("CHIME_BUNDLE_KEEP_HELPER") == "1"
	e := testEnv(t)
	e.Bundle = filepath.Join(t.TempDir(), "engine")
	if err := os.CopyFS(e.Bundle, os.DirFS(built)); err != nil {
		t.Fatal(err)
	}
	if !keep {
		for _, name := range []string{"ClaudeNotifier.app", "ClaudeNotifier.app.managed-runtime.json"} {
			if err := os.RemoveAll(filepath.Join(e.Bundle, "bin", name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	setUp(t, e)
	if !codexsetup.HasManagedHooks(e.CodexHome) {
		t.Fatal("no managed hooks")
	}
	bin := filepath.Join(e.CodexHome, codexsetup.InstallDirName, "bin")
	engine, err := filepath.EvalSymlinks(filepath.Join(bin, "claude-notifications"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "claude-notifications-" + runtime.GOOS + "-" + runtime.GOARCH; filepath.Base(engine) != want {
		t.Fatalf("copied engine %s, want %s", filepath.Base(engine), want)
	}
	if !keep {
		record(t, e.ControlRoot)
		return
	}
	l, _, err := installruntime.ReadOwnership(e.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	if l.Native == nil || l.Native.DecoderFloor != 1 {
		t.Fatalf("native record %+v, want decoder floor 1", l.Native)
	}
	if _, err := filepath.EvalSymlinks(filepath.Join(bin, "ClaudeNotifier.app")); err != nil {
		t.Fatal(err)
	}
}
