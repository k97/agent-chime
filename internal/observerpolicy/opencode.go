package observerpolicy

import (
	"encoding/json"
	"path/filepath"

	"github.com/777genius/agent-notifications/internal/desktopinstall"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// OpenCodePlugin is the file name of the plugin that setup registers.
const OpenCodePlugin = "agent-notifications.js"

// OpenCodeBinary names the engine that setup installs; "" on an unsupported platform.
func OpenCodeBinary(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64":
		return "claude-notifications-" + goos + "-" + goarch
	case "windows/amd64":
		return "claude-notifications-windows-amd64.exe"
	}
	return ""
}

// OpenCodeChannels validates OpenCode ownership and explicit consent in an
// already-read policy snapshot.
func OpenCodeChannels(s installruntime.PolicySnapshot, executable, goos, goarch string) (bool, bool) {
	if !OpenCodeRegistered(s, executable, goos, goarch) {
		return false, false
	}
	c := s.Installation.Ledger.Consumers[desktopinstall.OpenCodeConsumerID]
	id, owned := installruntime.OwnedFile(s.Installation.Ledger, c.Registration)
	if c.OpenCode == nil || !c.OpenCode.Valid() || !c.OpenCode.OriginBound || !owned || id.SHA256 != c.OpenCode.BundleSHA256 {
		return false, false
	}
	return OpenCodePolicy(s.Fields)
}

// OpenCodeRegistered checks the owned OpenCode command without requiring consent.
func OpenCodeRegistered(s installruntime.PolicySnapshot, executable, goos, goarch string) bool {
	if s.Installation.Recovery {
		return false
	}
	binary := OpenCodeBinary(goos, goarch)
	if binary == "" {
		return false
	}
	c, ok := s.Installation.Ledger.Consumers[desktopinstall.OpenCodeConsumerID]
	if !ok || c.Registration == "" || filepath.Base(c.Registration) != OpenCodePlugin || len(c.Commands) != 4 ||
		c.Commands[1] != "opencode-event" || c.Commands[2] != "--protocol" || c.Commands[3] != "1" {
		return false
	}
	executable, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return false
	}
	command, err := filepath.EvalSymlinks(c.Commands[0])
	if err != nil || command != executable || command != filepath.Join(c.RuntimeRoot, binary) {
		return false
	}
	if id, ok := installruntime.OwnedFile(s.Installation.Ledger, c.Registration); !ok || !id.Exists {
		return false
	}
	if id, ok := installruntime.OwnedFile(s.Installation.Ledger, command); !ok || !id.Exists {
		return false
	}
	return true
}

// OpenCodePolicy reads the two recorded channel leaves; both must be present.
func OpenCodePolicy(fields map[string]json.RawMessage) (bool, bool) {
	var route map[string]json.RawMessage
	if json.Unmarshal(fields["route"], &route) != nil {
		return false, false
	}
	var channels struct {
		Desktop *bool `json:"desktop"`
		Webhook *bool `json:"webhook"`
	}
	if json.Unmarshal(route["openCodeNotifications"], &channels) != nil || channels.Desktop == nil || channels.Webhook == nil {
		return false, false
	}
	return *channels.Desktop, *channels.Webhook
}
