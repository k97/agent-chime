//go:build linux

package main

import (
	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/notifier"
)

func newAntigravityDesktopPort(gate antigravityGate) notification.DeliveryPort {
	return antigravityLeasedDesktop{gate: gate, port: notifier.NewTerminalDesktopDelivery(notifier.SystemBootClock{})}
}
