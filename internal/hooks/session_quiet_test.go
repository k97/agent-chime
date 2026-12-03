package hooks

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/internal/analyzer"
	"github.com/777genius/agent-notifications/internal/codexsource"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/notifier"
	"github.com/777genius/agent-notifications/internal/sessionname"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func quietStore(t *testing.T, provider, id string, l sessionquiet.Level) *sessionquiet.Store {
	t.Helper()
	s := sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
	require.NoError(t, s.SetLevel(provider, id, l))
	return s
}

func quietConfig() *config.Config {
	cfg := config.DefaultConfig()
	cfg.Notifications.Desktop.Enabled = true
	cfg.Notifications.Desktop.ClickToFocus = false // no real terminal probe on PreToolUse
	cfg.Notifications.Webhook.Enabled = true
	return cfg
}

// quietHandler is a Claude handler: newTestHandler leaves the product empty,
// which no session level can be stored under.
func quietHandler(t *testing.T, cfg *config.Config) (*Handler, *mockNotifier, *mockWebhook) {
	t.Helper()
	h, desktop, hook := newTestHandler(t, cfg)
	h.product = ProductClaude
	return h, desktop, hook
}

func TestQuietDoesNotSwallowFollowingQuestion(t *testing.T) {
	cfg := quietConfig()
	cfg.Notifications.Webhook.Enabled = false
	sixty := 60
	cfg.Notifications.SuppressQuestionAfterTaskCompleteSeconds = &sixty
	cfg.Notifications.SuppressQuestionAfterAnyNotificationSeconds = &sixty
	h, desktop, _ := quietHandler(t, cfg)
	h.sessions = quietStore(t, "claude", "test-quiet-1", sessionquiet.Quiet)
	done := createTempTranscript(t, buildTranscriptWithTools([]string{"Write"}, 300))
	require.NoError(t, h.HandleHook("Stop", buildHookDataJSON(HookData{SessionID: "test-quiet-1", TranscriptPath: done, CWD: "/w/api"})))
	require.Equal(t, 0, desktop.callCount())
	require.NoError(t, h.HandleHook("PreToolUse", buildHookDataJSON(HookData{SessionID: "test-quiet-1", ToolName: "AskUserQuestion", CWD: "/w/api"})))
	require.Equal(t, 1, desktop.callCount())
	require.Equal(t, analyzer.StatusQuestion, desktop.lastCall().status)
}

func TestSoundOffKeepsWebhook(t *testing.T) {
	h, desktop, hook := quietHandler(t, quietConfig())
	h.sessions = quietStore(t, "claude", "test-quiet-2", sessionquiet.SoundOff)
	h.sendNotifications(analyzer.StatusTaskComplete, "done", "", "test-quiet-2", "/w/api", nil)
	require.True(t, hook.wasCalled())
	require.Equal(t, 1, desktop.lastCall().optionCount) // WithoutSoundOrBell
}

// optionID identifies a package-level option value; the option type is opaque here.
func optionID(o notifier.SendOption) uintptr { return reflect.ValueOf(o).Pointer() }

func TestSoundOffRequestsNoBell(t *testing.T) {
	h, desktop, _ := quietHandler(t, quietConfig())
	h.sessions = quietStore(t, "claude", "test-quiet-8", sessionquiet.SoundOff)
	h.sendNotifications(analyzer.StatusTaskComplete, "done", "", "test-quiet-8", "/w/api", nil)
	require.Equal(t, 1, desktop.callCount())
	require.Len(t, desktop.lastCall().opts, 1)
	assert.Equal(t, optionID(notifier.WithoutSoundOrBell()), optionID(desktop.lastCall().opts[0]))
}

func TestQuietKeepsPermissionAndDropsDone(t *testing.T) {
	h, desktop, hook := quietHandler(t, quietConfig())
	h.sessions = quietStore(t, "claude", "test-quiet-3", sessionquiet.Quiet)
	recorded := 0
	record := func() { recorded++ }

	got := h.sendNotifications(analyzer.StatusTaskComplete, "done", "", "test-quiet-3", "/w/api", record)
	assert.False(t, got.delivered())
	assert.Zero(t, desktop.callCount())
	assert.False(t, hook.wasCalled())
	assert.Zero(t, recorded, "a suppressed alert must not be recorded")

	h.sendNotifications(analyzer.StatusPermissionRequest, "allow?", "", "test-quiet-3", "/w/api", record)
	assert.Equal(t, 1, desktop.callCount())
	assert.True(t, hook.wasCalled())
	assert.Equal(t, 1, recorded)
}

func TestMuteSetDuringDelayApplies(t *testing.T) {
	cfg := quietConfig()
	cfg.Notifications.Webhook.Enabled = false
	delay := 5
	cfg.Notifications.NotifyDelaySeconds = &delay
	h, desktop, _ := quietHandler(t, cfg)
	h.sessions = quietStore(t, "claude", "test-quiet-4", sessionquiet.Notify)
	restore := sleepFunc
	t.Cleanup(func() { sleepFunc = restore })
	sleepFunc = func(time.Duration) {
		require.NoError(t, h.sessions.SetLevel("claude", "test-quiet-4", sessionquiet.MuteAll))
	}
	recorded := false

	h.sendNotifications(analyzer.StatusQuestion, "which?", "", "test-quiet-4", "/w/api", func() { recorded = true })

	assert.Zero(t, desktop.callCount())
	assert.False(t, recorded)
}

func TestUnreadableStoreStillAlerts(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agent-notifications")
	h, desktop, hook := quietHandler(t, quietConfig())
	h.sessions = sessionquiet.New(root)
	require.NoError(t, h.sessions.Seen("claude", "test-quiet-5", sessionquiet.Info{}))
	require.NoError(t, h.sessions.SetLevel("claude", "test-quiet-5", sessionquiet.MuteAll))
	key, err := sessionquiet.Key("claude", "test-quiet-5")
	require.NoError(t, err)
	// A damaged seen file makes Seen fail; a damaged level file reads as Notify.
	for _, suffix := range []string{".level.json", ".seen.json"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, "sessions", key+suffix), []byte("{"), 0600))
	}
	require.Error(t, h.sessions.Seen("claude", "test-quiet-5", sessionquiet.Info{}))

	h.sendNotifications(analyzer.StatusTaskComplete, "done", "", "test-quiet-5", "/w/api", nil)

	assert.Equal(t, 1, desktop.callCount())
	assert.True(t, hook.wasCalled())
}

func TestQuietRecordsSessionSeen(t *testing.T) {
	h, _, _ := quietHandler(t, quietConfig())
	h.sessions = sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))

	h.sendNotifications(analyzer.StatusTaskComplete, "done", "", "test-quiet-6", "/w/api", nil,
		hookNotificationDetails{branch: "main", branchFetched: true})
	// Without a cwd the session label names the session.
	h.sendNotifications(analyzer.StatusTaskComplete, "done", "", "test-quiet-7", "", nil,
		hookNotificationDetails{branchFetched: true})

	sessions, err := h.sessions.List(sessionquiet.ListLimit)
	require.NoError(t, err)
	got := map[string]string{}
	for _, s := range sessions {
		got[s.Key] = s.Provider + "|" + s.Name + "|" + s.Branch
	}
	named, err := sessionquiet.Key("claude", "test-quiet-6")
	require.NoError(t, err)
	unnamed, err := sessionquiet.Key("claude", "test-quiet-7")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		named:   "claude|api|main",
		unnamed: "claude|" + sessionname.GenerateSessionLabel("test-quiet-7") + "|",
	}, got)
}

func TestQuietStoreIsOpenedByConstructor(t *testing.T) {
	h, err := newHandlerWithConfig(t.TempDir(), config.DefaultConfig(), ProductClaude, nil)
	require.NoError(t, err)
	assert.NotNil(t, h.sessions)
}

func TestCodexAndQoderUseRawSessionID(t *testing.T) {
	for _, provider := range []Product{ProductCodex, ProductQoder} {
		t.Run(string(provider), func(t *testing.T) {
			muted := uniqueCodexSession(t)
			other := muted + "-other"
			store := quietStore(t, string(provider), muted, sessionquiet.MuteAll)
			stop := func(id string) (int, bool) {
				var h *Handler
				var desktop *mockNotifier
				var hook *mockWebhook
				input := `{}`
				if provider == ProductCodex {
					h, desktop, hook = newCodexTestHandler(t, codexsource.Decoded{
						Stop: codexStopData(id, "turn-1", "All tests pass.", false),
					})
				} else {
					h, desktop, hook = newTestHandler(t, codexTestConfig())
					h.product, h.source = ProductQoder, QoderSource{}
					input = fmt.Sprintf(`{"session_id":%q,"cwd":"/TEST-qoder","hook_event_name":"Stop","last_assistant_message":"Done"}`, id)
				}
				h.cfg.Notifications.Webhook.Enabled = true
				h.sessions = store
				require.NoError(t, h.HandleHook("Stop", strings.NewReader(input)))
				return desktop.callCount(), hook.wasCalled()
			}

			count, sent := stop(muted)
			assert.Zero(t, count)
			assert.False(t, sent)

			count, sent = stop(other)
			assert.Equal(t, 1, count)
			assert.True(t, sent)
		})
	}
}
