package antigravityinstall

import (
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

func TestRegistrationChannels(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	s, err := installruntime.ReadPolicySnapshot(ctx, r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	rc, _, err := readReceipt(r.ControlRoot, s.Installation.Ledger)
	if err != nil {
		t.Fatal(err)
	}
	binary := s.Installation.Ledger.Consumers[consumerID].Commands[0]
	if d, w := ChannelsFromSnapshot(s, r.ControlRoot, binary, rc.Binding, r.GOOS, r.GOARCH); d || !w {
		t.Fatalf("channels %v %v, want false true", d, w)
	}
	if d, w := ChannelsFromSnapshot(s, r.ControlRoot, binary, "different-binding", r.GOOS, r.GOARCH); d || w {
		t.Fatal("a different binding was admitted")
	}
	if !SnapshotCurrent(r.ControlRoot, s) {
		t.Fatal("fresh snapshot is not current")
	}
	writeHooks(t, hooks, orcaHooks) // our member gone
	if RegisteredFromSnapshot(s, r.ControlRoot, binary, rc.Binding, r.GOOS, r.GOARCH) {
		t.Fatal("registration admitted without our member")
	}
}
