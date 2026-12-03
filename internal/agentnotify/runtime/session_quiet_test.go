//go:build linux || darwin

package runtime

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/777genius/agent-notifications/internal/agentnotify"
	"github.com/777genius/agent-notifications/internal/agentnotify/origin"
	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/notifier"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/stretchr/testify/require"
)

type quietRun struct {
	b     *Backend
	store *sessionquiet.Store
	root  string
	ready int
	sent  []notification.Request
}

func quietBackend(t *testing.T) *quietRun {
	t.Helper()
	o := options(t)
	initialize(t, o)
	q := &quietRun{store: sessionquiet.New(o.ControlRoot), root: o.ControlRoot}
	o.DeliveryFactory = func(notifier.ManagedInstallation, string, notifier.BootClock) Delivery {
		return fakeDelivery{ready: func(notification.Request) { q.ready++ }, send: func(r notification.Request) string {
			q.sent = append(q.sent, r)
			return "submitted"
		}}
	}
	q.b = backend(t, o)
	return q
}

// The hooks' session ID (S) deliberately differs from the thread ID (T).
func quietCaller() origin.Context {
	return origin.Context{Provider: "codex", Namespace: "tests", SessionID: "T", QuietSessionID: "S", Provenance: origin.ClientMetadata, Locality: origin.Local, Interface: origin.Desktop}
}

func (q *quietRun) notify(id, category string, o origin.Context) agentnotify.Receipt {
	return q.b.Notify(context.Background(), agentnotify.Payload{Title: "test", Body: "literal", Category: category, RequestID: &id, Navigation: notification.None}, o, notification.Deadline{BootID: "boot", NotAfter: 110})
}

func (q *quietRun) requireSuppressed(t *testing.T, r agentnotify.Receipt) {
	t.Helper()
	require.Equal(t, "suppressed", r.Status, "%+v", r)
	require.Equal(t, "session_quiet", r.Reason)
	require.Zero(t, q.ready)
	require.Empty(t, q.sent)
}

func (q *quietRun) requireSubmitted(t *testing.T, r agentnotify.Receipt, silent bool) {
	t.Helper()
	require.Equal(t, "submitted", r.Status, "%+v", r)
	require.False(t, r.Replayed)
	require.Len(t, q.sent, 1)
	require.Equal(t, silent, q.sent[0].Silent)
}

func TestSessionQuietDropsRoutineNotifyOnly(t *testing.T) {
	q := quietBackend(t)
	require.NoError(t, q.store.SetLevel("codex", "S", sessionquiet.Quiet))
	q.requireSuppressed(t, q.notify("info", "info", quietCaller()))
	q.requireSuppressed(t, q.notify("progress", "progress", quietCaller()))
	q.requireSubmitted(t, q.notify("attention", "attention", quietCaller()), false)
}

func TestSessionMuteAllDropsAttentionWithoutConsumingTheRequest(t *testing.T) {
	q := quietBackend(t)
	require.NoError(t, q.b.Quiet().SetLevel("codex", "S", sessionquiet.MuteAll))
	require.Equal(t, sessionquiet.MuteAll, q.store.Level("codex", "S"))
	q.requireSuppressed(t, q.notify("R", "attention", quietCaller()))
	require.NoError(t, q.store.SetLevel("codex", "S", sessionquiet.Notify))
	q.requireSubmitted(t, q.notify("R", "attention", quietCaller()), false)
}

func TestSessionSoundOffSubmitsSilently(t *testing.T) {
	q := quietBackend(t)
	require.NoError(t, q.store.SetLevel("codex", "S", sessionquiet.SoundOff))
	q.requireSubmitted(t, q.notify("R", "info", quietCaller()), true)
}

func TestSessionQuietIgnoresOtherKeys(t *testing.T) {
	// A level stored under the thread ID is not the hooks' session.
	q := quietBackend(t)
	require.NoError(t, q.store.SetLevel("codex", "T", sessionquiet.MuteAll))
	q.requireSubmitted(t, q.notify("R", "info", quietCaller()), false)

	// Claude's own notify has no quiet ID, so Sound off leaves it audible.
	q = quietBackend(t)
	require.NoError(t, q.store.SetLevel("claude", "T", sessionquiet.SoundOff))
	claude := quietCaller()
	claude.Provider, claude.QuietSessionID = "claude", ""
	q.requireSubmitted(t, q.notify("R", "info", claude), false)
}

func TestSessionQuietDamagedStoreDelivers(t *testing.T) {
	q := quietBackend(t)
	require.NoError(t, q.store.SetLevel("codex", "S", sessionquiet.MuteAll))
	key, err := sessionquiet.Key("codex", "S")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(q.root, "sessions", key+".level.json"), []byte("damaged"), 0600))
	q.requireSubmitted(t, q.notify("R", "info", quietCaller()), false)
}
