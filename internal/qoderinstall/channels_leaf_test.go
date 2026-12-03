package qoderinstall

import (
	"encoding/json"
	"testing"

	"github.com/777genius/agent-notifications/internal/observerpolicy"
)

// The app reads Qoder consent through the leaf; both must always agree.
func TestQoderChannelsUsesLeaf(t *testing.T) {
	for _, route := range []string{"", `{}`, `{"qoderNotifications":{"desktop":true,"webhook":false}}`, `{"qoderNotifications":{"desktop":true}}`, `{`} {
		d, w, err := channels(map[string]json.RawMessage{"route": []byte(route)})
		wantD, wantW, wantErr := observerpolicy.RouteChannels([]byte(route), "qoderNotifications")
		if d != wantD || w != wantW || (err != nil) != (wantErr != nil) {
			t.Errorf("channels(%s) = %v %v %v", route, d, w, err)
		}
	}
}
