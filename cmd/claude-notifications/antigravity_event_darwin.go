//go:build darwin

package main

import (
	"path/filepath"

	"github.com/777genius/agent-notifications/internal/antigravityinstall"
	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/notifier"
)

func newAntigravityDesktopPort(gate antigravityGate) notification.DeliveryPort {
	return notifier.NewStructuredDelivery(antigravityinstall.NativeInstallation{ControlRoot: gate.args.ControlRoot, Executable: gate.executable, Binding: gate.args.Binding, Expected: gate.expected}, filepath.Join(gate.args.ControlRoot, "antigravity-native-spool"))
}
