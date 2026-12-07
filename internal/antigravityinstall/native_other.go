//go:build !darwin

package antigravityinstall

import (
	"context"
	"errors"

	"github.com/777genius/agent-notifications/internal/notifier"
)

func (NativeInstallation) Acquire(context.Context) (notifier.NativeLease, error) {
	return nil, errors.New("antigravity native desktop delivery is macOS only")
}
