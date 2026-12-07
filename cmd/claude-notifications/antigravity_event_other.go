//go:build !darwin && !linux

package main

import "github.com/777genius/agent-notifications/internal/notification"

// No Windows identity yet: a nil port reports the desktop channel unavailable.
func newAntigravityDesktopPort(antigravityGate) notification.DeliveryPort { return nil }
