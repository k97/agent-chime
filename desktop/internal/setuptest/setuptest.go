// Package setuptest assembles engine bundles for setup tests, for tests only.
package setuptest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

// Bundle assembles an engine bundle from the repository's own files with a
// stub engine and no ClaudeNotifier.app, so setup stages and registers no
// native helper. The stub is never executed.
func Bundle(t testing.TB) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Join(filepath.Dir(file), "..", "..", "..")
	bundle := t.TempDir()
	for _, rel := range []string{
		".claude-plugin/plugin.json", "bin/hook-wrapper.sh", "bin/codex-hook-wrapper.sh", "bin/install.sh",
		"config/config.json", "sounds", "skills/agent-notifications/SKILL.md", "scripts/iterm2-select-tab.py",
		"portable-package", "claude_icon.png", "LICENSE",
	} {
		src, dst := filepath.Join(repo, filepath.FromSlash(rel)), filepath.Join(bundle, filepath.FromSlash(rel))
		info, err := os.Stat(src)
		if err != nil {
			t.Fatal(err)
		}
		if info.IsDir() {
			err = os.CopyFS(dst, os.DirFS(src))
		} else {
			err = copyFile(src, dst, info.Mode())
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// The record refuses an engine without the writer protocol markers.
	stub := "#!/bin/sh\n# Test stub engine, never executed.\nexit 1\n# " + installruntime.WriterProtocolMarker + " " +
		installruntime.LocalWriterProtocolMarker + " " + installruntime.OpenCodeWriterProtocolMarker + " " +
		installruntime.WindowsWriterProtocolMarker + "\n"
	engine := filepath.Join(bundle, "bin", "claude-notifications-"+runtime.GOOS+"-"+runtime.GOARCH)
	if err := os.WriteFile(engine, []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	return bundle
}

func copyFile(src, dst string, mode os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, mode.Perm())
}

// Record writes a shared record at control holding consumers, with runtime
// root root ("" for none), as the engine would commit it. No file is owned.
func Record(t testing.TB, control, root string, consumers map[string]installruntime.Consumer) {
	t.Helper()
	if consumers == nil {
		consumers = map[string]installruntime.Consumer{}
	}
	data, err := json.Marshal(installruntime.Ledger{Schema: 1, ID: "test", Generation: 1, RuntimeRoot: root, Consumers: consumers, Files: map[string]installruntime.Identity{}})
	if err == nil {
		err = os.MkdirAll(control, 0o700)
	}
	if err == nil {
		err = os.Chmod(control, 0o700) // the record refuses a control folder others can read
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(control, "ownership.json"), data, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}
