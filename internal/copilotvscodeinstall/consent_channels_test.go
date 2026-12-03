package copilotvscodeinstall

import (
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

func TestCursorConsentChannels(t *testing.T) {
	f := newCursorFixture(t)
	s, err := installruntime.ReadPolicySnapshot(cursorContext(t), f.b.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadCursorConsent(s, f.b)
	if err != nil {
		t.Fatal(err)
	}
	if d, w := c.Channels(); d || w {
		t.Fatal("fresh binding must be off")
	}
	if d, w := (Consent{desktop: true}).Channels(); !d || w {
		t.Fatal("channels not reported separately")
	}
}
