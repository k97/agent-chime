package notifier

import (
	"context"
	"runtime"
	"testing"

	"github.com/777genius/agent-notifications/internal/analyzer"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/stretchr/testify/require"
)

func TestWithoutSoundOrBell(t *testing.T) {
	o := resolveSendOptions([]SendOption{WithoutSoundOrBell()})
	require.True(t, o.muteSound)
	require.True(t, o.noBell)
}

// CI (Linux) only. macOS never rings the bell, and on Windows this path would
// show a real toast.
func TestSoundOffSkipsTerminalBell(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("runs in Linux CI only")
	}
	rings := 0
	previousBell, previousBeeep := ringTerminalBell, beeepNotify
	t.Cleanup(func() { ringTerminalBell, beeepNotify = previousBell, previousBeeep })
	ringTerminalBell = func(context.Context) { rings++ }
	beeepNotify = func(_, _ string, _ any) error { return nil }
	cfg := config.DefaultConfig()
	enabled := true
	cfg.Notifications.Desktop.TerminalBell = &enabled
	cfg.Notifications.Desktop.ClickToFocus = false // skips the daemon and verified-terminal paths

	// No installed runtime and no deadline: Linux delivery stops before any
	// effect, so its error is expected and only the ring count matters.
	send := func(level sessionquiet.Level) {
		_ = New(cfg).SendDesktopContext(context.Background(), analyzer.StatusTaskComplete, "fixed", "session", t.TempDir(),
			WithSessionGate(func() sessionquiet.Gate {
				return sessionquiet.Decide(level, string(analyzer.StatusTaskComplete))
			}))
	}
	send(sessionquiet.SoundOff)
	require.Zero(t, rings)
	send(sessionquiet.Notify) // control: proves delivery reaches the bell
	require.Equal(t, 1, rings)
}
