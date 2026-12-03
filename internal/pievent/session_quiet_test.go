package pievent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/pisource"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/777genius/agent-notifications/internal/webhook"
	"github.com/stretchr/testify/require"
)

func TestSessionLevelGatesPiAlerts(t *testing.T) {
	delivered := Receipt{Status: "submitted", Reason: "hook_handoff", Desktop: "submitted", Webhook: "submitted"}
	dropped := Receipt{Status: "suppressed", Reason: "session_quiet", Desktop: "session_quiet", Webhook: "session_quiet"}
	broken := filepath.Join(t.TempDir(), "not-a-directory")
	require.NoError(t, os.WriteFile(broken, nil, 0600))
	for _, kind := range []pisource.Kind{pisource.Completed, pisource.Failed, pisource.Question} {
		for _, level := range []sessionquiet.Level{"", "broken", sessionquiet.Notify, sessionquiet.SoundOff, sessionquiet.Quiet, sessionquiet.MuteAll} {
			t.Run(string(kind)+"/"+string(level), func(t *testing.T) {
				c, f, g := fixture(t)
				f.Kind = kind
				switch level {
				case "": // no store
				case "broken":
					c.Sessions = sessionquiet.New(broken)
				default:
					c.Sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
					require.NoError(t, c.Sessions.SetLevel("pi", f.SessionID, level))
				}
				var requests []DesktopRequest
				webhooks := 0
				c.Desktop = func(_ context.Context, r DesktopRequest) error { requests = append(requests, r); return nil }
				c.SendWebhook = func(context.Context, *config.Config, webhook.SendContext) error { webhooks++; return nil }
				r := c.Consume(context.Background(), f, deadline())
				require.Equal(t, g.acquired, g.released)
				if level == sessionquiet.MuteAll || level == sessionquiet.Quiet && kind == pisource.Completed {
					require.Equal(t, dropped, r)
					require.Empty(t, requests)
					require.Zero(t, webhooks)
					return
				}
				require.Equal(t, delivered, r)
				require.Len(t, requests, 1)
				require.Equal(t, 1, webhooks)
				require.Equal(t, level == sessionquiet.SoundOff, requests[0].Silent)
			})
		}
	}
}

// A replayed observation is still reported as a duplicate, and only one that
// cleared the checks lists its session, named after its folder.
func TestSessionLevelGateFollowsPiChecks(t *testing.T) {
	c, f, g := fixture(t)
	c.Sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
	c.Desktop = func(context.Context, DesktopRequest) error { return nil }
	g.changeAfterChannels = true
	require.Equal(t, "revoked", c.Consume(context.Background(), f, deadline()).Desktop)
	list, err := c.Sessions.List(sessionquiet.ListLimit)
	require.NoError(t, err)
	require.Empty(t, list)
	g.changeAfterChannels, g.revoke = false, false
	require.Equal(t, "duplicate", c.Consume(context.Background(), f, deadline()).Desktop)
	f.ObservationID = "00000000-0000-4000-8000-000000000001"
	require.Equal(t, "submitted", c.Consume(context.Background(), f, deadline()).Desktop)
	list, err = c.Sessions.List(sessionquiet.ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "pi", list[0].Provider)
	require.Equal(t, filepath.Base(f.CWD), list[0].Name)
}
