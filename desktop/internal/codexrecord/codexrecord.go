// Package codexrecord lays out the native Codex plugin install recorded in
// desktop/testdata/codex-plugin, for tests only.
package codexrecord

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Version is the plugin version in the recording.
const Version = "1.51.6"

// Plugin writes the recorded config.toml and plugin cache into codexHome, with
// the cached files empty. enabled false is the user turning the plugin off in
// Codex; versions lay the recorded version folder out under other names too.
func Plugin(t testing.TB, codexHome string, enabled bool, versions ...string) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "codex-plugin")
	config, err := os.ReadFile(filepath.Join(dir, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !enabled {
		config = []byte(strings.Replace(string(config), "enabled = true", "enabled = false", 1))
	}
	write(t, filepath.Join(codexHome, "config.toml"), config)
	paths, err := os.ReadFile(filepath.Join(dir, "cache-paths.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) == 0 {
		versions = []string{Version}
	}
	for _, line := range strings.Split(string(paths), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, v := range versions {
			write(t, filepath.Join(codexHome, filepath.FromSlash(strings.Replace(line, "/"+Version+"/", "/"+v+"/", 1))), nil)
		}
	}
}

func write(t testing.TB, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
