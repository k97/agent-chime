// Package sessionquiet owns per-session quiet levels: the level-by-event table
// and the small file store that delivery paths, chat and the app share.
package sessionquiet

import "fmt"

// Level is how loud one agent session may be.
type Level string

const (
	Notify   Level = "notify"
	SoundOff Level = "sound_off"
	Quiet    Level = "quiet"
	MuteAll  Level = "mute_all"
)

var labels = map[Level]string{Notify: "Notify", SoundOff: "Sound off", Quiet: "Quiet", MuteAll: "Mute all"}

// ParseLevel accepts only the stored values.
func ParseLevel(s string) (Level, error) {
	if _, ok := labels[Level(s)]; !ok {
		return "", fmt.Errorf("unknown quiet level %q", s)
	}
	return Level(s), nil
}

// Label is the user-facing name; an unknown level behaves, and reads, as Notify.
func (l Level) Label() string {
	if label, ok := labels[l]; ok {
		return label
	}
	return labels[Notify]
}

// Events sent by the MCP notify tool, which have no hook status of their own.
const (
	EventMCPInfo      = "mcp_info"
	EventMCPProgress  = "mcp_progress"
	EventMCPAttention = "mcp_attention"
)

// Gate is what a delivery path must withhold. The zero value delivers as
// configured; NoDesktop drops the whole local alert, its sound included.
type Gate struct{ NoDesktop, Silent, NoWebhook bool }

// Decide applies a level to an event. Only the listed routine events are
// dropped under Quiet, so an event added later still alerts.
func Decide(l Level, event string) Gate {
	drop := Gate{NoDesktop: true, NoWebhook: true}
	switch l {
	case SoundOff:
		return Gate{Silent: true}
	case MuteAll:
		return drop
	case Quiet:
		switch event {
		case "task_complete", "review_complete", "agent_stopping", EventMCPInfo, EventMCPProgress:
			return drop
		}
	}
	return Gate{}
}
