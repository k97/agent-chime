package notifier

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/internal/analyzer"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/stretchr/testify/require"
)

// delayedLevel sets a one second notify delay and returns a gate whose level
// changes from from to to well before that delay ends.
func delayedLevel(t *testing.T, cfg *config.Config, from, to sessionquiet.Level) SendOption {
	t.Helper()
	delay := 1
	cfg.Notifications.NotifyDelaySeconds = &delay
	var level atomic.Value
	level.Store(from)
	change := time.AfterFunc(100*time.Millisecond, func() { level.Store(to) })
	t.Cleanup(func() { change.Stop() })
	return WithSessionGate(func() sessionquiet.Gate {
		return sessionquiet.Decide(level.Load().(sessionquiet.Level), string(analyzer.StatusTaskComplete))
	})
}

// No installed runtime is given, so on macOS a gate that is not honoured stops
// before any native effect instead of showing a real banner.
func TestSessionGateDropsAlertQuietedDuringDelay(t *testing.T) {
	for _, to := range []sessionquiet.Level{sessionquiet.MuteAll, sessionquiet.Quiet} {
		t.Run(string(to), func(t *testing.T) {
			cfg := config.DefaultConfig()
			gate := delayedLevel(t, cfg, sessionquiet.Notify, to)
			err := New(cfg).SendDesktopContext(context.Background(), analyzer.StatusTaskComplete, "fixed", "session", t.TempDir(), gate)
			require.ErrorIs(t, err, ErrDesktopSuppressed)
		})
	}
}
