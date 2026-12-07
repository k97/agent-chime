//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// startDetached runs the command in its own session, so it outlives the app,
// with note first (if any) and then its output in <cache>/agent-chime-uninstall.log,
// beside the agent-chime folder, which the uninstaller moves to the Trash.
func startDetached(note, name string, args ...string) error {
	dir, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(dir, "agent-chime-uninstall.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	if note != "" {
		if _, err := log.WriteString(note + "\n"); err != nil {
			return err
		}
	}
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
