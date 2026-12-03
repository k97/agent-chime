package observerpolicy

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/777genius/agent-notifications/internal/agentnotify/portable"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

func TestPiChannelsMatchesPiAuthority(t *testing.T) {
	for _, c := range []struct {
		name, route              string
		desktop, webhook, exists bool
		denied                   bool
	}{
		{name: "no route", route: ""},
		{name: "missing key", route: `{"other":{}}`},
		{name: "valid", route: `{"piNotifications":{"desktop":true,"webhook":false},"foreign":1}`, desktop: true, exists: true},
		{name: "webhook", route: `{"piNotifications":{"desktop":false,"webhook":true}}`, webhook: true, exists: true},
		{name: "missing leaf", route: `{"piNotifications":{"desktop":true}}`, exists: true, denied: true},
		{name: "extra key", route: `{"piNotifications":{"desktop":true,"webhook":false,"WEBHOOK":true}}`, exists: true, denied: true},
		{name: "null entry", route: `{"piNotifications":null}`, exists: true, denied: true},
		{name: "null leaf", route: `{"piNotifications":{"desktop":null,"webhook":true}}`, exists: true, denied: true},
		{name: "null route", route: `null`, denied: true},
		{name: "non-boolean", route: `{"piNotifications":{"desktop":"true","webhook":false}}`, exists: true, denied: true},
		{name: "invalid JSON", route: `{`, denied: true},
	} {
		desktop, webhook, exists, err := PiChannels([]byte(c.route))
		if desktop != c.desktop || webhook != c.webhook || exists != c.exists || errors.Is(err, ErrDenied) != c.denied || !c.denied && err != nil {
			t.Errorf("%s: PiChannels = %v %v %v %v", c.name, desktop, webhook, exists, err)
		}
	}
}

// committed returns a snapshot whose ledger holds exactly b's consumer.
func committed(t *testing.T, integration portable.Integration) (installruntime.PolicySnapshot, portable.Binding) {
	t.Helper()
	dir := t.TempDir()
	b := portable.Binding{Version: 1, Integration: integration, InstallationID: "i", BindingID: "b", ScopeID: "user",
		ComponentID: "c", Owner: "existing-installer", ScopeRoot: filepath.Join(dir, "scope"), DataRoot: filepath.Join(dir, "data"),
		ControlRoot: filepath.Join(dir, "control"), GlobalConfig: filepath.Join(dir, "config.json"), RuntimeRoot: dir, Primary: "primary"}
	key, consumer, _, err := b.Registration()
	if err != nil {
		t.Fatal(err)
	}
	var s installruntime.PolicySnapshot
	s.Installation.Ledger = installruntime.Ledger{ID: b.ComponentID, Owner: b.Owner, RuntimeRoot: b.RuntimeRoot,
		Consumers: map[string]installruntime.Consumer{key: consumer}}
	return s, b
}

func TestPiRecordedRejectsOtherIntegrations(t *testing.T) {
	for _, integration := range []portable.Integration{portable.Cursor, portable.CopilotVSCode} {
		if s, b := committed(t, integration); PiRecorded(s, b) || !Recorded(s, b) {
			t.Errorf("%s: PiRecorded %v, Recorded %v", integration, PiRecorded(s, b), Recorded(s, b))
		}
	}
	s, b := committed(t, portable.Pi)
	if !PiRecorded(s, b) || Recorded(s, b) {
		t.Fatalf("pi: PiRecorded %v, Recorded %v", PiRecorded(s, b), Recorded(s, b))
	}
	recovering, pending, edited := s, s, b
	recovering.Installation.Recovery = true
	pending.Installation.Ledger.PendingMutation = &installruntime.PendingMutation{}
	edited.GlobalConfig += ".other"
	if PiRecorded(recovering, b) || PiRecorded(pending, b) || PiRecorded(s, edited) {
		t.Fatal("an unsettled or uncommitted Pi binding was admitted")
	}
}
