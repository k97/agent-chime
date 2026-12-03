package observerpolicy

import (
	"encoding/json"

	"github.com/777genius/agent-notifications/internal/agentnotify/portable"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// PiChannelKey is the policy route entry that holds Pi's two channel leaves.
const PiChannelKey = "piNotifications"

// PiChannels reads Pi's recorded channel choices; err is ErrDenied.
func PiChannels(route json.RawMessage) (desktop, webhook, exists bool, err error) {
	var fields map[string]json.RawMessage
	if len(route) > 0 && (json.Unmarshal(route, &fields) != nil || fields == nil) {
		return false, false, false, ErrDenied
	}
	raw, exists := fields[PiChannelKey]
	if !exists {
		return false, false, false, nil
	}
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil || value == nil || value["desktop"] == nil || value["webhook"] == nil {
		return false, false, true, ErrDenied
	}
	var desktopValue, webhookValue *bool
	if json.Unmarshal(value["desktop"], &desktopValue) != nil || desktopValue == nil || json.Unmarshal(value["webhook"], &webhookValue) != nil || webhookValue == nil {
		return false, false, true, ErrDenied
	}
	for key := range value {
		if key != "desktop" && key != "webhook" {
			return false, false, true, ErrDenied
		}
	}
	return *desktopValue, *webhookValue, true, nil
}

// PiRecorded reports whether s holds the committed consumer of the Pi binding b,
// with no unfinished setup. It is apart from Recorded, whose callers rely on it
// to refuse every other integration.
func PiRecorded(s installruntime.PolicySnapshot, b portable.Binding) bool {
	return b.Integration == portable.Pi && !s.Installation.Recovery && s.Installation.Ledger.PendingMutation == nil &&
		portable.ExactCommittedBinding(s.Installation.Ledger, b)
}
