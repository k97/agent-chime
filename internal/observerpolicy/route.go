package observerpolicy

import (
	"encoding/json"
	"fmt"
)

// RouteChannels reads the channel leaves under key of a policy route. An absent
// entry allows nothing; a present one must hold both leaves.
func RouteChannels(route json.RawMessage, key string) (desktop, webhook bool, err error) {
	if len(route) == 0 {
		return false, false, nil
	}
	var entries map[string]json.RawMessage
	if json.Unmarshal(route, &entries) != nil {
		return false, false, fmt.Errorf("invalid %s channel policy", key)
	}
	if len(entries[key]) == 0 {
		return false, false, nil
	}
	var value struct{ Desktop, Webhook *bool }
	if json.Unmarshal(entries[key], &value) != nil || value.Desktop == nil || value.Webhook == nil {
		return false, false, fmt.Errorf("both %s consent fields required", key)
	}
	return *value.Desktop, *value.Webhook, nil
}
