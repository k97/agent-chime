//go:build darwin

package antigravityinstall

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/notifier"
)

type nativeLease struct {
	bundle  string
	release func()
	once    sync.Once
}

func (l *nativeLease) BundlePath() string { return l.bundle }
func (l *nativeLease) ExecutablePath() string {
	return filepath.Join(l.bundle, "Contents", "MacOS", "terminal-notifier-modern")
}
func (l *nativeLease) Release() { l.once.Do(l.release) }

func (n NativeInstallation) Acquire(ctx context.Context) (notifier.NativeLease, error) {
	s, release, err := installruntime.AcquirePolicyLease(ctx, n.ControlRoot, n.Expected)
	if err != nil {
		return nil, err
	}
	desktop, _ := ChannelsFromSnapshot(s, n.ControlRoot, n.Executable, n.Binding, runtime.GOOS, runtime.GOARCH)
	if !desktop || s.Installation.Ledger.Native == nil || s.Installation.Ledger.Native.DecoderFloor < 1 {
		release()
		return nil, errors.New("antigravity desktop consent or verified native helper unavailable")
	}
	return &nativeLease{bundle: s.Installation.Ledger.Native.Path, release: release}, nil
}
