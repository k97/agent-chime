// Package copilotvscodeinstall owns binding-scoped Local consent and effect
// authority. This checkpoint supplies no installer, receipt producer or CLI.
package copilotvscodeinstall

import (
	"encoding/json"

	"github.com/777genius/agent-notifications/internal/agentnotify/portable"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/observerpolicy"
)

var ErrDenied = observerpolicy.ErrDenied

// Choices changes exactly the three owned leaves. Nil preserves only consent
// from the same recorded binding; a fresh registration starts with all false.
type Choices struct{ Desktop, Webhook, Manual *bool }

// Consent is an immutable observation of explicit user intent, not an effect
// grant. Only ReadConsent can retain affirmative omitted choices.
type Consent struct {
	binding                  portable.Binding
	desktop, webhook, manual bool
	recorded                 bool
}

// Channels reports the recorded desktop and webhook intent; the zero value is off.
func (c Consent) Channels() (desktop, webhook bool) { return c.desktop, c.webhook }

// ReadConsent refuses malformed containers and any mismatched registration.
// Missing/null/nonboolean leaves deny independently. Shared enabled is neither
// borrowed for native channels nor changed by a Local selection.
func ReadConsent(s installruntime.PolicySnapshot, b portable.Binding) (Consent, error) {
	var out Consent
	if b.Integration != portable.CopilotVSCode || !recorded(s, b) {
		return out, ErrDenied
	}
	route, err := observerpolicy.PolicyObject(s.Fields["route"], true)
	if err != nil {
		return out, err
	}
	local, err := observerpolicy.PolicyObject(route["copilotVSCodeNotifications"], true)
	if err != nil {
		return out, err
	}
	manual, err := observerpolicy.PolicyObject(local["manual"], true)
	if err != nil {
		return out, err
	}
	return Consent{binding: b, recorded: true, desktop: observerpolicy.ExplicitTrue(local["desktop"]), webhook: observerpolicy.ExplicitTrue(local["webhook"]), manual: observerpolicy.ExplicitTrue(manual["enabled"])}, nil
}

// CursorChoices owns only the two native Stop channel leaves.
type CursorChoices struct{ Desktop, Webhook *bool }

// ReadCursorConsent observes this exact registration's explicit native intent.
// Unknown, missing, null and nonboolean leaves cannot enable a channel.
func ReadCursorConsent(s installruntime.PolicySnapshot, b portable.Binding) (Consent, error) {
	desktop, webhook, err := observerpolicy.CursorConsent(s, b)
	if err != nil {
		return Consent{}, err
	}
	return Consent{binding: b, recorded: true, desktop: desktop, webhook: webhook}, nil
}

// CursorPolicyPatch computes just desired consent. Existing caller generation
// and policy CAS, followed by the existing leaf merger, own mutation.
func CursorPolicyPatch(b portable.Binding, choices CursorChoices, previous *Consent) (map[string]json.RawMessage, error) {
	if b.Integration != portable.Cursor {
		return nil, ErrDenied
	}
	if _, _, _, err := b.Registration(); err != nil {
		return nil, err
	}
	saved := Consent{}
	if previous != nil {
		if !previous.recorded || previous.binding != b {
			return nil, ErrDenied
		}
		saved = *previous
	}
	desktop, webhook := saved.desktop, saved.webhook
	if choices.Desktop != nil {
		desktop = *choices.Desktop
	}
	if choices.Webhook != nil {
		webhook = *choices.Webhook
	}
	return observerpolicy.CursorRoute(desktop, webhook)
}

// PolicyPatch computes desired intent only. It cannot produce physical proof or
// authorize a backend. The caller must still use generation AND policy-byte CAS.
// Kernel leaf merging preserves unknown nested and sibling members.
func PolicyPatch(b portable.Binding, choices Choices, previous *Consent) (map[string]json.RawMessage, error) {
	if b.Integration != portable.CopilotVSCode {
		return nil, ErrDenied
	}
	if _, _, _, err := b.Registration(); err != nil {
		return nil, err
	}
	saved := Consent{}
	if previous != nil {
		if !previous.recorded || previous.binding != b {
			return nil, ErrDenied
		}
		saved = *previous
	}
	pick := func(choice *bool, old bool) bool {
		if choice != nil {
			return *choice
		}
		return old
	}
	value := struct {
		Desktop bool `json:"desktop"`
		Webhook bool `json:"webhook"`
		Manual  struct {
			Enabled bool `json:"enabled"`
		} `json:"manual"`
	}{Desktop: pick(choices.Desktop, saved.desktop), Webhook: pick(choices.Webhook, saved.webhook)}
	value.Manual.Enabled = pick(choices.Manual, saved.manual)
	raw, err := json.Marshal(map[string]any{"copilotVSCodeNotifications": value})
	return map[string]json.RawMessage{"route": raw}, err
}
