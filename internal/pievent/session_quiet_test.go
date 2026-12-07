package pievent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/pisource"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/777genius/agent-notifications/internal/webhook"
	"github.com/stretchr/testify/require"
)

// gatedSender stands in for the composed notifier: it applies the session gate
// when it sends and records the gate of each banner shown.
func gatedSender(banners *[]sessionquiet.Gate) DesktopSender {
	return func(_ context.Context, r DesktopRequest) error {
		gate := r.SessionGate()
		if gate.NoDesktop {
			return notification.ErrSuppressed
		}
		*banners = append(*banners, gate)
		return nil
	}
}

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
				var banners []sessionquiet.Gate
				webhooks := 0
				c.Desktop = gatedSender(&banners)
				c.SendWebhook = func(context.Context, *config.Config, webhook.SendContext) error { webhooks++; return nil }
				r := c.Consume(context.Background(), f, deadline())
				require.Equal(t, g.acquired, g.released)
				if level == sessionquiet.MuteAll || level == sessionquiet.Quiet && kind == pisource.Completed {
					require.Equal(t, dropped, r)
					require.Empty(t, banners)
					require.Zero(t, webhooks)
					return
				}
				require.Equal(t, delivered, r)
				require.Len(t, banners, 1)
				require.Equal(t, 1, webhooks)
				require.Equal(t, level == sessionquiet.SoundOff, banners[0].Silent)
			})
		}
	}
}

// A level chosen while the sender waits applies to the pending banner, and the
// session is already listed so that it can be chosen.
func TestPiDesktopReadsLevelAfterTheSenderWaits(t *testing.T) {
	for _, tc := range []struct {
		from, to sessionquiet.Level
		desktop  string
		banners  int
		silent   bool
	}{
		{sessionquiet.Notify, sessionquiet.MuteAll, "session_quiet", 0, false},
		{sessionquiet.Notify, sessionquiet.Quiet, "session_quiet", 0, false},
		{sessionquiet.Notify, sessionquiet.SoundOff, "submitted", 1, true},
		{sessionquiet.SoundOff, sessionquiet.Notify, "submitted", 1, false},
		{sessionquiet.Quiet, sessionquiet.Notify, "submitted", 1, false},
		{sessionquiet.MuteAll, sessionquiet.Notify, "submitted", 1, false},
	} {
		t.Run(string(tc.from)+" to "+string(tc.to), func(t *testing.T) {
			c, f, _ := fixture(t)
			c.Sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
			require.NoError(t, c.Sessions.SetLevel("pi", f.SessionID, tc.from))
			var banners []sessionquiet.Gate
			send := gatedSender(&banners)
			c.Desktop = func(ctx context.Context, r DesktopRequest) error {
				list, err := c.Sessions.List(sessionquiet.ListLimit)
				require.NoError(t, err)
				require.Len(t, list, 1)
				require.Equal(t, filepath.Base(f.CWD), list[0].Name)
				require.NoError(t, c.Sessions.SetLevel("pi", f.SessionID, tc.to))
				return send(ctx, r)
			}
			c.SendWebhook = func(context.Context, *config.Config, webhook.SendContext) error { return nil }
			r := c.Consume(context.Background(), f, deadline())
			require.Equal(t, tc.desktop, r.Desktop, "%+v", r)
			require.Len(t, banners, tc.banners)
			if tc.banners == 1 {
				require.Equal(t, tc.silent, banners[0].Silent)
			}
		})
	}
}

// The webhook is claimed after the desktop sender returns, so a level chosen
// while the sender waited applies to it.
func TestPiWebhookReadsLevelAtItsOwnClaim(t *testing.T) {
	for _, tc := range []struct {
		from, to sessionquiet.Level
		webhooks int
	}{
		{sessionquiet.Notify, sessionquiet.MuteAll, 0},
		{sessionquiet.Notify, sessionquiet.Quiet, 0},
		{sessionquiet.SoundOff, sessionquiet.MuteAll, 0},
		{sessionquiet.SoundOff, sessionquiet.Notify, 1},
	} {
		t.Run(string(tc.from)+" to "+string(tc.to), func(t *testing.T) {
			c, f, _ := fixture(t)
			c.Sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
			require.NoError(t, c.Sessions.SetLevel("pi", f.SessionID, tc.from))
			webhooks := 0
			c.Desktop = func(context.Context, DesktopRequest) error {
				return c.Sessions.SetLevel("pi", f.SessionID, tc.to)
			}
			c.SendWebhook = func(context.Context, *config.Config, webhook.SendContext) error { webhooks++; return nil }
			r := c.Consume(context.Background(), f, deadline())
			require.Equal(t, tc.webhooks, webhooks, "%+v", r)
		})
	}
}

// A replayed observation is still reported as a duplicate, and only one that
// cleared the checks lists its session, named after its folder.
func TestSessionLevelGateFollowsPiChecks(t *testing.T) {
	c, f, g := fixture(t)
	c.Sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
	c.Desktop = gatedSender(new([]sessionquiet.Gate))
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
