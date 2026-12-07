package sessionquiet

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecide(t *testing.T) {
	drop, deliver := Gate{NoDesktop: true, NoWebhook: true}, Gate{}
	routine := []string{"task_complete", "review_complete", "agent_stopping", EventMCPInfo, EventMCPProgress}
	alerting := []string{"question", "permission_request", "plan_ready", "session_limit_reached", "api_error",
		"api_error_overloaded", "agent_error", "opencode_error", "unknown", "added_next_year", EventMCPAttention}
	for _, e := range append(append([]string{}, routine...), alerting...) {
		require.Equal(t, deliver, Decide(Notify, e))
		require.Equal(t, Gate{Silent: true}, Decide(SoundOff, e))
		require.Equal(t, drop, Decide(MuteAll, e))
		require.Equal(t, deliver, Decide(Level("garbage"), e))
	}
	for _, e := range routine {
		require.Equal(t, drop, Decide(Quiet, e), e)
	}
	for _, e := range alerting {
		require.Equal(t, deliver, Decide(Quiet, e), e)
	}
}

func TestParseLevelAndLabel(t *testing.T) {
	for l, label := range map[Level]string{Notify: "Notify", SoundOff: "Sound off", Quiet: "Quiet", MuteAll: "Mute all"} {
		got, err := ParseLevel(string(l))
		require.NoError(t, err)
		require.Equal(t, l, got)
		require.Equal(t, label, l.Label())
	}
	for _, bad := range []string{"", "loud", "Quiet", "mute-all"} {
		_, err := ParseLevel(bad)
		require.Error(t, err, bad)
	}
}
