package piauthority

import (
	"errors"
	"testing"

	"github.com/777genius/agent-notifications/internal/observerpolicy"
)

// The app reads Pi consent through the leaf; both must always agree.
func TestChannelChoicesUsesLeaf(t *testing.T) {
	if ChannelKey != observerpolicy.PiChannelKey {
		t.Fatal(ChannelKey)
	}
	for _, route := range []string{"", `{}`, `{"piNotifications":{"desktop":true,"webhook":false}}`, `{"piNotifications":{"desktop":true}}`, `null`} {
		d, w, exists, err := channelChoices([]byte(route))
		wantD, wantW, wantExists, wantErr := observerpolicy.PiChannels([]byte(route))
		if d != wantD || w != wantW || exists != wantExists || errors.Is(err, ErrDenied) != (wantErr != nil) || wantErr == nil && err != nil {
			t.Errorf("channelChoices(%s) = %v %v %v %v", route, d, w, exists, err)
		}
	}
}
