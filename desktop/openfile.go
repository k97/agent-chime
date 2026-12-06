package main

import (
	"errors"
	"os"
	"os/exec"

	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/internal/config"
)

// openFileCommand names the program that opens path in a text editor. The path
// is one argument, so a space in it needs no quoting.
func openFileCommand(goos, path string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", []string{"-t", path}
	case "windows":
		return "notepad.exe", []string{path}
	}
	return "xdg-open", []string{path}
}

// runCommand starts the program without waiting for it: notepad.exe runs until
// the person closes it. Tests replace it; none may start an editor.
var runCommand = func(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap it
	return nil
}

// OpenSettingsFile opens the shared settings file in the person's editor. The
// frontend sends nothing: the path comes from config.Resolve, and opening never
// creates the file.
func (a *App) OpenSettingsFile() error {
	sel, err := config.Resolve(config.SnapshotEnv())
	if err != nil {
		return settings.Readable(err)
	}
	if !sel.Exists {
		return errors.New("There is no settings file yet. Open Sounds once to create it.")
	}
	// Exists is any entry: a folder would open a file manager, not an editor.
	if info, err := os.Stat(sel.Path); err != nil || !info.Mode().IsRegular() {
		return errors.New("The settings path is not a file, so nothing was opened.")
	}
	name, args := openFileCommand(goos, sel.Path)
	return runCommand(name, args...)
}
