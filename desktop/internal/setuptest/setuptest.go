// Package setuptest assembles engine bundles for setup tests, for tests only.
package setuptest

import (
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
