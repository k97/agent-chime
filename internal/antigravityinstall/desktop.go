package antigravityinstall

import (
	"github.com/777genius/agent-notifications/internal/desktopinstall"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

const (
	consumerID = desktopinstall.AntigravityConsumerID
	routeKey   = "antigravityNotifications"
)

// NativeInstallation leaves the sole effect lease with the existing Mac
// backend. It validates this Antigravity binding and desktop consent under that lease.
type NativeInstallation struct {
	ControlRoot, Executable, Binding string
	Expected                         installruntime.PolicySnapshot
}
