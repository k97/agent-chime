package main

import (
	"slices"
	"testing"
)

func TestOSSettingsCommand(t *testing.T) {
	for _, c := range []struct {
		goos, pane, name string
		args             []string
	}{
		{"darwin", "notifications", "open", []string{"x-apple.systempreferences:com.apple.Notifications-Settings.extension"}},
		{"windows", "notifications", "rundll32", []string{"url.dll,FileProtocolHandler", "ms-settings:notifications"}},
		{"linux", "notifications", "", nil},
		{"darwin", "sound", "open", []string{"x-apple.systempreferences:com.apple.Sound-Settings.extension"}},
		{"windows", "sound", "", nil}, // the alert volume warning is macOS only
		{"linux", "sound", "", nil},
	} {
		name, args := osSettingsCommand(c.goos, c.pane)
		if name != c.name || !slices.Equal(args, c.args) {
			t.Errorf("%s %s: got %q %q, want %q %q", c.goos, c.pane, name, args, c.name, c.args)
		}
	}
}
