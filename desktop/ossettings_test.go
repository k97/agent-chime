package main

import (
	"slices"
	"testing"
)

func TestOSSettingsCommand(t *testing.T) {
	for _, c := range []struct {
		goos, name string
		args       []string
	}{
		{"darwin", "open", []string{"x-apple.systempreferences:com.apple.Notifications-Settings.extension"}},
		{"windows", "rundll32", []string{"url.dll,FileProtocolHandler", "ms-settings:notifications"}},
		{"linux", "", nil},
	} {
		name, args := osSettingsCommand(c.goos)
		if name != c.name || !slices.Equal(args, c.args) {
			t.Errorf("%s: got %q %q, want %q %q", c.goos, name, args, c.name, c.args)
		}
	}
}
