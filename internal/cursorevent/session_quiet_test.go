package cursorevent_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/analyzer"
	"github.com/777genius/agent-notifications/internal/config"
	cursor "github.com/777genius/agent-notifications/internal/cursorevent"
	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/777genius/agent-notifications/internal/webhook"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const conversation = "TEST-private-conversation-秘密"

type quietPorts struct {
	desktop []notification.Request
	webhook []webhook.SendContext
}

func quietFixture(t *testing.T) (cursor.Consumer, *quietPorts) {
	t.Helper()
	c, _ := fixture(t)
	on := true
	c.Config.Notifications.Desktop.Sound, c.Config.Notifications.Desktop.SystemSound = true, &on
	p := &quietPorts{}
	c.Desktop = desktopFunc(func(_ context.Context, r notification.Request) notification.Receipt {
		p.desktop = append(p.desktop, r)
		return notification.Receipt{Status: "submitted"}
	})
	c.SendWebhook = func(_ context.Context, _ *config.Config, m webhook.SendContext) error {
		p.webhook = append(p.webhook, m)
		return nil
	}
	return c, p
}

// run consumes a new stop observation with the given native status.
func run(t *testing.T, c cursor.Consumer, status string) cursor.Receipt {
	t.Helper()
	input := strings.Replace(frame, `"status":"completed"`, `"status":"`+status+`"`, 1)
	input = strings.Replace(input, "TEST-private-generation", uuid.NewString(), 1)
	return consume(t, c, facts(t, input))
}

func levelStore(t *testing.T, l sessionquiet.Level) *sessionquiet.Store {
	t.Helper()
	s := sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
	require.NoError(t, s.SetLevel("cursor", conversation, l))
	return s
}

var (
	cursorDelivered = cursor.Receipt{Status: "submitted", Desktop: "submitted", Webhook: "submitted"}
	cursorDropped   = cursor.Receipt{Status: "suppressed", Reason: "session_quiet", Desktop: "suppressed", Webhook: "suppressed"}
)

func TestCursorErrorSurvivesQuiet(t *testing.T) {
	c, p := quietFixture(t)
	c.Sessions = levelStore(t, sessionquiet.Quiet)
	require.Equal(t, cursorDelivered, run(t, c, "error"))
	require.Len(t, p.desktop, 1)
	require.Len(t, p.webhook, 1)
	require.False(t, p.desktop[0].Silent)
	// Only the level decision treats the run as an error.
	require.Equal(t, analyzer.StatusAgentStopping, p.webhook[0].Status)
	require.Equal(t, cursorDropped, run(t, c, "completed"))
	require.Equal(t, cursorDropped, run(t, c, "aborted"))
	require.Len(t, p.desktop, 1)
	require.Len(t, p.webhook, 1)
}

func TestSessionLevelGatesCursorAlerts(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "not-a-directory")
	require.NoError(t, os.WriteFile(broken, nil, 0600))
	for _, status := range []string{"completed", "aborted", "error"} {
		for _, tc := range []struct {
			name         string
			store        *sessionquiet.Store
			drop, silent bool
		}{
			{"no store", nil, false, false},
			{"notify", levelStore(t, sessionquiet.Notify), false, false},
			{"sound off", levelStore(t, sessionquiet.SoundOff), false, true},
			{"mute all", levelStore(t, sessionquiet.MuteAll), true, false},
			{"broken store", sessionquiet.New(broken), false, false},
		} {
			t.Run(status+"/"+tc.name, func(t *testing.T) {
				c, p := quietFixture(t)
				c.Sessions = tc.store
				r := run(t, c, status)
				if tc.drop {
					require.Equal(t, cursorDropped, r)
					require.Empty(t, p.desktop)
					require.Empty(t, p.webhook)
					return
				}
				require.Equal(t, cursorDelivered, r)
				require.Len(t, p.desktop, 1)
				require.Len(t, p.webhook, 1)
				require.Equal(t, tc.silent, p.desktop[0].Silent)
				require.Equal(t, !tc.silent, p.desktop[0].Policy.SoundEnabled)
			})
		}
	}
}

// A replayed stop is still reported as a duplicate, and only a stop that
// cleared the checks lists its session.
func TestSessionLevelGateFollowsCursorChecks(t *testing.T) {
	c, _ := quietFixture(t)
	c.Sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
	c.Gate = testGate{channels: cursor.Channels{Desktop: true}, recheck: func(context.Context, cursor.Binding, cursor.Channel) bool { return false }}
	f := facts(t, frame)
	require.Equal(t, "revoked", consume(t, c, f).Reason)
	list, err := c.Sessions.List(sessionquiet.ListLimit)
	require.NoError(t, err)
	require.Empty(t, list)
	c.Gate = testGate{channels: cursor.Channels{Desktop: true}}
	require.Equal(t, "duplicate", consume(t, c, f).Reason)
	require.Equal(t, "submitted", run(t, c, "completed").Status)
	list, err = c.Sessions.List(sessionquiet.ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "cursor", list[0].Provider)
}
