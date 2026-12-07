package main

import (
	"os"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/testenv"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

// The updater compares the version it is given with the published one, so every copy must agree.
func TestVersionCopies(t *testing.T) {
	for path, want := range map[string]string{
		"build/config.yml":        `version: "` + version + `" # The application version`,
		"build/darwin/Info.plist": "<key>CFBundleShortVersionString</key><string>" + version + "</string>",
		"frontend/src/about.ts":   `export const version = "` + version + `";`,
	} {
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(strings.Join(strings.Fields(string(data)), ""), strings.Join(strings.Fields(want), "")) {
			t.Errorf("%s does not carry version %s: %v", path, version, err)
		}
	}
}

// Only a release build with a signing key ever updates itself.
func TestUpdatesStayOff(t *testing.T) {
	testenv.Set(t, t.TempDir())
	for _, c := range [][2]string{{"", "key"}, {"yes", ""}} {
		if on, err := initUpdates((*updater.Updater)(nil), c[0], c[1]); on || err != nil {
			t.Errorf("release %q key %q: %v %v", c[0], c[1], on, err)
		}
	}
	if err := (&App{}).CheckForUpdates(); err == nil {
		t.Error("CheckForUpdates started without updates")
	}
}
