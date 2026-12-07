// Package observerpolicy holds the read-only checks of observer registrations
// and consent. It is a leaf: a program can inspect an installation through it
// without linking the notification backends.
package observerpolicy

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/777genius/agent-notifications/internal/agentnotify/portable"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// ErrDenied is shared with copilotvscodeinstall, which owns the effect authority.
var ErrDenied = errors.New("copilot_vscode_authority_unavailable")

// Recorded reports whether s holds the exact consumer record of b.
// There is deliberately no fixed Local consumer key. Native and later manual
// transport both use portable.Binding.Registration's canonical SHA256 identity.
func Recorded(s installruntime.PolicySnapshot, b portable.Binding) bool {
	l := s.Installation.Ledger
	if (b.Integration != portable.CopilotVSCode && b.Integration != portable.Cursor) || s.Installation.Recovery || l.PendingMutation != nil ||
		l.ID == "" || l.ID != b.ComponentID || l.Owner != b.Owner || l.WriterFloor > installruntime.SupportedWriterFloor {
		return false
	}
	key, want, _, err := b.Registration()
	return err == nil && reflect.DeepEqual(l.Consumers[key], want)
}

// PolicyObject decodes a policy container; absent admits a missing one as empty.
func PolicyObject(raw json.RawMessage, absent bool) (map[string]json.RawMessage, error) {
	if raw == nil && absent {
		return map[string]json.RawMessage{}, nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil, ErrDenied
	}
	return fields, nil
}

// ExplicitTrue reports whether a policy leaf is the boolean true.
func ExplicitTrue(raw json.RawMessage) bool { return bytes.Equal(bytes.TrimSpace(raw), []byte("true")) }

// CursorConsent observes the explicit native intent of this exact registration.
// Unknown, missing, null and nonboolean leaves cannot enable a channel.
func CursorConsent(s installruntime.PolicySnapshot, b portable.Binding) (desktop, webhook bool, err error) {
	if b.Integration != portable.Cursor || !Recorded(s, b) {
		return false, false, ErrDenied
	}
	route, err := PolicyObject(s.Fields["route"], true)
	if err != nil {
		return false, false, err
	}
	cursor, err := PolicyObject(route["cursorNotifications"], true)
	if err != nil {
		return false, false, err
	}
	return ExplicitTrue(cursor["desktop"]), ExplicitTrue(cursor["webhook"]), nil
}

// CursorRoute is the policy patch that records the two Cursor channel leaves.
// It validates nothing: the caller must hold a valid Cursor registration.
func CursorRoute(desktop, webhook bool) (map[string]json.RawMessage, error) {
	raw, err := json.Marshal(map[string]any{"cursorNotifications": struct {
		Desktop bool `json:"desktop"`
		Webhook bool `json:"webhook"`
	}{desktop, webhook}})
	return map[string]json.RawMessage{"route": raw}, err
}
