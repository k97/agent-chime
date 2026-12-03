package opencodeevent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/777genius/agent-notifications/internal/webhook"
	"github.com/stretchr/testify/require"
)

func TestSessionLevelGatesOpenCodeAlerts(t *testing.T) {
	const session = "ses_private_sentinel" // every private literal
	delivered := Receipt{Status: "submitted", Desktop: "submitted", Webhook: "submitted"}
	dropped := Receipt{Status: "suppressed", Reason: "session_quiet"}
	broken := filepath.Join(t.TempDir(), "not-a-directory")
	require.NoError(t, os.WriteFile(broken, nil, 0600))
	for _, kind := range []string{"turn_idle_verified", "question_asked", "permission_asked", "terminal_error"} {
		for _, level := range []sessionquiet.Level{"", "broken", sessionquiet.Notify, sessionquiet.SoundOff, sessionquiet.Quiet, sessionquiet.MuteAll} {
			t.Run(kind+"/"+string(level), func(t *testing.T) {
				ctx, c, _ := composedFixture(t, "http://127.0.0.1:1", true)
				switch level {
				case "": // no store
				case "broken":
					c.Sessions = sessionquiet.New(broken)
				default:
					// The composer's root: session files sit beside admission state.
					c.Sessions = sessionquiet.New(c.ControlRoot)
					require.NoError(t, c.Sessions.SetLevel("opencode", session, level))
				}
				var requests []notification.Request
				webhooks := 0
				c.Desktop = func(*Handoff) notification.DeliveryPort {
					return desktopFunc(func(_ context.Context, r notification.Request) notification.Receipt {
						requests = append(requests, r)
						return notification.Receipt{Status: "submitted"}
					})
				}
				c.SendWebhook = func(context.Context, *config.Config, webhook.SendContext) error { webhooks++; return nil }
				got := c.Consume(ctx, time.Now(), ownedLiteral(t, "v1", kind))
				if level == sessionquiet.MuteAll || level == sessionquiet.Quiet && kind == "turn_idle_verified" {
					require.Equal(t, dropped, got)
					require.Empty(t, requests)
					require.Zero(t, webhooks)
				} else {
					require.Equal(t, delivered, got)
					require.Len(t, requests, 1)
					require.Equal(t, 1, webhooks)
					require.Equal(t, level == sessionquiet.SoundOff, requests[0].Silent)
					require.Equal(t, level != sessionquiet.SoundOff, requests[0].Policy.SoundEnabled)
				}
				// The admission claim is spent either way.
				require.Equal(t, string(Duplicate), c.Consume(ctx, time.Now(), ownedLiteral(t, "v1", kind)).Reason)
				if level == sessionquiet.Notify {
					list, err := c.Sessions.List(sessionquiet.ListLimit)
					require.NoError(t, err)
					require.Len(t, list, 1)
					require.Equal(t, "opencode", list[0].Provider)
					require.Empty(t, list[0].Name)
				}
			})
		}
	}
}

// A level reports itself only when it removed a channel the settings had on.
func TestSessionQuietNotReportedForChannelsAlreadyOff(t *testing.T) {
	ctx, c, _ := composedFixture(t, "http://127.0.0.1:1", true)
	file := filepath.Join(c.ControlRoot, "agent-notifications.json")
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	off := strings.Replace(string(data), `"task_complete":{"title":"CONFIG_PRIVATE_SENTINEL"}`, `"task_complete":{"title":"CONFIG_PRIVATE_SENTINEL","enabled":false}`, 1)
	require.NotEqual(t, string(data), off)
	require.NoError(t, os.WriteFile(file, []byte(off), 0600))
	c.Sessions = sessionquiet.New(c.ControlRoot)
	require.NoError(t, c.Sessions.SetLevel("opencode", "ses_private_sentinel", sessionquiet.MuteAll))
	c.Desktop = func(*Handoff) notification.DeliveryPort { t.Fatal("desktop reached"); return nil }
	c.SendWebhook = func(context.Context, *config.Config, webhook.SendContext) error {
		t.Fatal("webhook reached")
		return nil
	}
	got := c.Consume(ctx, time.Now(), ownedLiteral(t, "v1", "turn_idle_verified"))
	require.Equal(t, Receipt{Status: "suppressed", Reason: "channels_disabled"}, got)
}
