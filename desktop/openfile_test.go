package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/testenv"
)

func TestOpenFileCommand(t *testing.T) {
	const path = "/Users/some one/.config/settings file.json" // a space stays inside one argument
	for _, c := range []struct {
		goos, name string
		args       []string
	}{
		{"darwin", "open", []string{"-t", path}},
		{"windows", "notepad.exe", []string{path}},
		{"linux", "xdg-open", []string{path}},
		{"freebsd", "xdg-open", []string{path}},
	} {
		name, args := openFileCommand(c.goos, path)
		if name != c.name || !slices.Equal(args, c.args) {
			t.Errorf("%s: got %q %q, want %q %q", c.goos, name, args, c.name, c.args)
		}
	}
}

// stubRun replaces runCommand for the test and records what would have started.
func stubRun(t *testing.T) *[][]string {
	t.Helper()
	var started [][]string
	old := runCommand
	runCommand = func(name string, args ...string) error {
		started = append(started, append([]string{name}, args...))
		return nil
	}
	t.Cleanup(func() { runCommand = old })
	return &started
}

func TestOpenSettingsFileMissing(t *testing.T) {
	testenv.Set(t, t.TempDir())
	started := stubRun(t)
	sel, err := config.Resolve(config.SnapshotEnv())
	if err != nil || sel.Exists {
		t.Fatalf("setup: %+v, %v", sel, err)
	}
	err = (&App{}).OpenSettingsFile()
	if err == nil || err.Error() != "There is no settings file yet. Open Sounds once to create it." {
		t.Fatalf("err = %v", err)
	}
	if len(*started) != 0 {
		t.Errorf("started %q", *started)
	}
	if _, err := os.Lstat(sel.Path); !os.IsNotExist(err) {
		t.Errorf("opening created the file: %v", err)
	}
}

func TestOpenSettingsFileOpensTheSharedFile(t *testing.T) {
	testenv.Set(t, t.TempDir())
	started := stubRun(t)
	sel, err := config.Resolve(config.SnapshotEnv())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(sel.Path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sel.Path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (&App{}).OpenSettingsFile(); err != nil {
		t.Fatal(err)
	}
	name, args := openFileCommand(goos, sel.Path)
	if want := [][]string{append([]string{name}, args...)}; !slices.EqualFunc(*started, want, slices.Equal) {
		t.Errorf("started %q, want %q", *started, want)
	}
}

func TestOpenSettingsFileRefusesWhatIsNotAFile(t *testing.T) {
	testenv.Set(t, t.TempDir())
	started := stubRun(t)
	sel, err := config.Resolve(config.SnapshotEnv())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sel.Path, 0o755); err != nil { // a folder where the file belongs
		t.Fatal(err)
	}
	err = (&App{}).OpenSettingsFile()
	if err == nil || err.Error() != "The settings path is not a file, so nothing was opened." {
		t.Fatalf("err = %v", err)
	}
	if len(*started) != 0 {
		t.Errorf("started %q", *started)
	}
}

func TestOpenSettingsFileErrorIsReadable(t *testing.T) {
	testenv.Set(t, t.TempDir())
	started := stubRun(t)
	sel, err := config.Resolve(config.SnapshotEnv())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(sel.Path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sel.Path+".tmp", nil, 0o644); err != nil { // a save that was cut short: Resolve asks for recovery
		t.Fatal(err)
	}
	err = (&App{}).OpenSettingsFile()
	if want := sel.Path + ": " + string(config.ConfigRecoveryRequired); err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if len(*started) != 0 {
		t.Errorf("started %q", *started)
	}
}
