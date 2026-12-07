package geminievent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/geminisource"
	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/777genius/agent-notifications/internal/webhook"
	"github.com/stretchr/testify/require"
)

func TestSessionLevelGatesGeminiAlerts(t *testing.T) {
	delivered := Receipt{Status: "submitted", Desktop: "submitted", Webhook: "submitted"}
	dropped := Receipt{Status: "suppressed", Reason: "session_quiet", Desktop: "session_quiet", Webhook: "session_quiet"}
	done := geminisource.Facts{Event: geminisource.AfterAgent}
	permission := geminisource.Facts{Event: geminisource.Notification, Subtype: geminisource.ToolPermission}
	broken := filepath.Join(t.TempDir(), "not-a-directory")
	require.NoError(t, os.WriteFile(broken, nil, 0600))
	for _, tc := range []struct {
		name   string
		level  sessionquiet.Level // empty: no store
		event  geminisource.Facts
		want   Receipt
		silent bool
	}{
		{"no store", "", done, delivered, false},
		{"notify", sessionquiet.Notify, done, delivered, false},
		{"quiet done", sessionquiet.Quiet, done, dropped, false},
		{"quiet permission", sessionquiet.Quiet, permission, delivered, false},
		{"sound off done", sessionquiet.SoundOff, done, delivered, true},
		{"sound off permission", sessionquiet.SoundOff, permission, delivered, true},
		{"mute done", sessionquiet.MuteAll, done, dropped, false},
		{"mute permission", sessionquiet.MuteAll, permission, dropped, false},
		{"broken store", "broken", done, delivered, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, facts, deadline := consumerFixture(t)
			on := true
			c.Config.Notifications.Desktop.Sound, c.Config.Notifications.Desktop.SystemSound = true, &on
			facts.Event, facts.Subtype = tc.event.Event, tc.event.Subtype
			switch tc.level {
			case "":
			case "broken":
				c.Sessions = sessionquiet.New(broken)
			default:
				c.Sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
				require.NoError(t, c.Sessions.SetLevel("gemini", facts.SessionID, tc.level))
			}
			var requests []notification.Request
			webhooks := 0
			c.Desktop = deliveryFunc(func(_ context.Context, r notification.Request) notification.Receipt {
				requests = append(requests, r)
				return notification.Receipt{Status: "submitted"}
			})
			c.SendWebhook = func(context.Context, *config.Config, webhook.SendContext) error { webhooks++; return nil }
			require.Equal(t, tc.want, c.Consume(context.Background(), facts, deadline))
			if tc.want == dropped {
				require.Empty(t, requests)
				require.Zero(t, webhooks)
				return
			}
			require.Len(t, requests, 1)
			require.Equal(t, 1, webhooks)
			require.Equal(t, tc.silent, requests[0].Silent)
			require.Equal(t, !tc.silent, requests[0].Policy.SoundEnabled)
		})
	}
}

// A replayed event is still reported as a duplicate, and only an event that
// cleared the checks lists its session.
func TestSessionLevelGateFollowsGeminiChecks(t *testing.T) {
	c, facts, deadline := consumerFixture(t)
	c.Sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
	c.Desktop = deliveryFunc(func(context.Context, notification.Request) notification.Receipt {
		return notification.Receipt{Status: "submitted"}
	})
	c.Gate = testGate{channels: Channels{Desktop: true}, check: func(context.Context, Binding, Channel) bool { return false }}
	require.Equal(t, "revoked", c.Consume(context.Background(), facts, deadline).Desktop)
	list, err := c.Sessions.List(sessionquiet.ListLimit)
	require.NoError(t, err)
	require.Empty(t, list)
	c.Gate = testGate{channels: Channels{Desktop: true}}
	require.Equal(t, "duplicate", c.Consume(context.Background(), facts, deadline).Desktop)
	facts.Timestamp = "2026-10-01T05:00:01Z"
	require.Equal(t, "submitted", c.Consume(context.Background(), facts, deadline).Desktop)
	list, err = c.Sessions.List(sessionquiet.ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "gemini", list[0].Provider)
}
