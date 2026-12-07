//go:build darwin

package desktopinstall

import "testing"

func TestAntigravityIdentity(t *testing.T) {
	id, err := identityFor(AntigravityDesktop)
	if err != nil {
		t.Fatal(err)
	}
	if id.consumer != AntigravityConsumerID || id.spool != "antigravity-native-spool" || id.appID != "" || id.shortcut != "" {
		t.Fatalf("identity = %+v", id)
	}
}
