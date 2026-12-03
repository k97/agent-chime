//go:build darwin

package notifier

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/777genius/agent-notifications/internal/analyzer"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/stretchr/testify/require"
)

// The native helper is an inert script that records its arguments.
func TestSessionGateSoundFollowsLevelChosenDuringDelay(t *testing.T) {
	for _, tc := range []struct {
		name      string
		from, to  sessionquiet.Level // empty: no gate option
		delivered bool
		audible   bool
	}{
		{"no option", "", "", true, true},
		{"sound off during delay", sessionquiet.Notify, sessionquiet.SoundOff, true, false},
		{"back to notify from sound off", sessionquiet.SoundOff, sessionquiet.Notify, true, true},
		{"back to notify from mute all", sessionquiet.MuteAll, sessionquiet.Notify, true, true},
		{"mute all during delay", sessionquiet.Notify, sessionquiet.MuteAll, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			cue, record, helper := filepath.Join(root, "cue.wav"), filepath.Join(root, "args"), filepath.Join(root, "helper")
			require.NoError(t, os.WriteFile(cue, []byte("inert fixture, never played"), 0600))
			require.NoError(t, os.WriteFile(helper, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+record+"'\n"), 0700))
			cfg := config.DefaultConfig()
			off := false
			cfg.Notifications.Desktop.Sound, cfg.Notifications.Desktop.Volume = true, 1
			cfg.Notifications.Desktop.ClickToFocus, cfg.Notifications.Desktop.TerminalBundleID = false, "test.invalid.terminal"
			cfg.Notifications.RespectDisplaySleep = &off
			status := cfg.Statuses[string(analyzer.StatusTaskComplete)]
			status.Sound = cue
			cfg.Statuses[string(analyzer.StatusTaskComplete)] = status
			opts := []SendOption{WithInstalledRuntime(root, helper)}
			if tc.from != "" {
				opts = append(opts, delayedLevel(t, cfg, tc.from, tc.to))
			}
			err := New(cfg).SendDesktopContext(context.Background(), analyzer.StatusTaskComplete, "fixed", "session", root, opts...)
			args, readErr := os.ReadFile(record)
			if !tc.delivered {
				require.ErrorIs(t, err, ErrDesktopSuppressed)
				require.ErrorIs(t, readErr, os.ErrNotExist)
				return
			}
			require.NoError(t, err)
			require.NoError(t, readErr)
			require.Contains(t, string(args), "-nosound")
			if tc.audible {
				require.Contains(t, string(args), "-soundFile\n"+cue)
			} else {
				require.NotContains(t, string(args), "-soundFile")
			}
		})
	}
}
