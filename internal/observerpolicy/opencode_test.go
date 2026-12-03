package observerpolicy

import "testing"

// These names are what setup writes to disk; renaming one orphans installations.
func TestOpenCodeBinaryNames(t *testing.T) {
	for platform, want := range map[[2]string]string{
		{"linux", "amd64"}:   "claude-notifications-linux-amd64",
		{"linux", "arm64"}:   "claude-notifications-linux-arm64",
		{"darwin", "amd64"}:  "claude-notifications-darwin-amd64",
		{"darwin", "arm64"}:  "claude-notifications-darwin-arm64",
		{"windows", "amd64"}: "claude-notifications-windows-amd64.exe",
		{"windows", "arm64"}: "",
		{"freebsd", "amd64"}: "",
	} {
		if got := OpenCodeBinary(platform[0], platform[1]); got != want {
			t.Errorf("OpenCodeBinary(%v) = %q, want %q", platform, got, want)
		}
	}
}
