package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
)

func TestMaskAddress(t *testing.T) {
	for raw, want := range map[string]string{
		"https://hooks.slack.com/services/T0/B0/secret": "https://hooks.slack.com/…",
		"https://u:secret@example.com/x?token=secret":   "https://example.com/…",
		"https://example.com/${TOKEN}":                  "https://example.com/…",
		"${CHIME_HOOK}":                                 "${CHIME_HOOK}",
		"secret":                                        "…",
		"":                                              "",
		// Only a whole variable name is shown as stored.
		"${CHIME_HOOK}/secret":               "…",
		"${A}secret${B}":                     "…",
		"example.invalid/secret":             "…",
		"u:secret@example.invalid/x":         "…",
		"//example.invalid/secret":           "…",
		"https://example.invalid/%zz/secret": "…",
		// A host the parser accepts but that is no host name may hold the secret.
		"https://example.invalid&token=secret":      "…",
		"https://example.invalid;jsessionid=secret": "…",
		"https://example.invalid=secret":            "…",
		"https://example.invalid$secret":            "…",
		"https://example.invalid,secret":            "…",
		"https://example.invalid!secret":            "…",
		"https://example.invalid'secret":            "…",
		"https://example.invalid(secret":            "…",
		"https://example.invalid)secret":            "…",
		"https://example.invalid*secret":            "…",
		"https://example.invalid+secret":            "…",
		"https://example.invalid_secret":            "…",
		"https://[::1%25secret]/x":                  "…",
		"https://[secret!]/x":                       "…",
		"https://[::1]secret/x":                     "…",
		"https://example.invalid:secret/x":          "…",
		// Only the engine's schemes are shown; any other may be the secret.
		"secret://example.invalid/x":        "…",
		"ftp://example.invalid/secret":      "…",
		"HTTP://Example.invalid/secret":     "http://Example.invalid/…",
		"http://127.0.0.1:8080/secret":      "http://127.0.0.1:8080/…",
		"https://[2001:db8::1]:8443/secret": "https://[2001:db8::1]:8443/…",
		"https://a-b.example.invalid":       "https://a-b.example.invalid/…",
		// An unencoded / ? or # inside what was meant as the user part ends the host early: the front part may be the secret.
		"https://tok/en@host.invalid":   "…",
		"https://tok?en@host.invalid":   "…",
		"https://tok#en@host.invalid":   "…",
		"https://us:er/pw@host.invalid": "…",
		// A bare variable name is shown as stored, like a braced one.
		"$CHIME_HOOK":        "$CHIME_HOOK",
		"$CHIME_HOOK/secret": "…",
	} {
		if got := maskAddress(raw); got != want {
			t.Errorf("%q: %q, want %q", raw, got, want)
		}
	}
}

const hookURL = "https://u:secret@example.invalid/services/secret?token=secret"

func TestWebhookAddressNeverReturned(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"webhook":{"enabled":true,"preset":"slack","URL":"`+hookURL+`"}}}`)
	loaded := loadDelivery(t, "")
	saved := saveDelivery(t, "", change("webhook.preset", `"discord"`))
	for _, v := range []Delivery{loaded, saved} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte("secret")) {
			t.Fatalf("address leaked: %s", b)
		}
		if v.Webhook == nil || v.Webhook.Address != "https://example.invalid/…" || !v.Webhook.Enabled {
			t.Fatalf("webhook %+v", v.Webhook)
		}
	}
	if saved.Webhook.Preset != "discord" || saved.Webhook.Format != "json" {
		t.Errorf("saved %+v", saved.Webhook)
	}
}

func TestWebhookSaveErrorHidesAddress(t *testing.T) {
	setup(t)
	for _, changes := range [][]DeliveryChange{
		{change("webhook.preset", `"telegram"`), change("webhook.url", `"`+hookURL+`"`), change("webhook.enabled", "true")},
		{change("webhook.url", `["`+hookURL+`"]`)},
		{change("webhook.url", `"`+hookURL)},
		{change("webhook.chatId", `{"secret":1}`)},
	} {
		_, err := SaveDelivery("", "", "darwin", loadDelivery(t, "").Revision, changes)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", changes[0].Key, err)
		}
	}
}

func wantRefusal(t *testing.T, stored, want string, c DeliveryChange) {
	t.Helper()
	path := setup(t)
	write(t, path, stored)
	if err := refused(t, path, "", c); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s=%s: %v, want %q", c.Key, c.Value, err, want)
	}
}

func TestWebhookEnableNeedsAddress(t *testing.T) {
	const want = "Enter the webhook address before turning webhooks on."
	wantRefusal(t, `{}`, want, change("webhook.enabled", "true"))
	wantRefusal(t, `{"notifications":{"webhook":{"enabled":true,"url":"https://example.invalid/x"}}}`, want, change("webhook.url", `""`))
}

func TestWebhookTelegramNeedsChatID(t *testing.T) {
	const want = "Telegram also needs a chat ID."
	wantRefusal(t, `{"notifications":{"webhook":{"preset":"telegram","url":"https://example.invalid/x"}}}`, want, change("webhook.enabled", "true"))
	wantRefusal(t, `{"notifications":{"webhook":{"enabled":true,"preset":"telegram","url":"https://example.invalid/x","Chat_ID":"42"}}}`, want, change("webhook.chatId", `""`))
}

func TestWebhookCustomTextRefusesPayloadFields(t *testing.T) {
	const want = "The custom service with text format can't use the payload fields in the settings file."
	wantRefusal(t, `{"notifications":{"webhook":{"enabled":true,"url":"https://example.invalid/x","payloadFields":{"a":"b"}}}}`, want, change("webhook.format", `"text"`))
}

func TestWebhookReportsVariable(t *testing.T) {
	path := setup(t)
	// The engine expands the address with os.ExpandEnv: ${NAME} and $NAME, never a lone $.
	for url, want := range map[string]bool{"https://example.com/${TOKEN}": true, "https://example.invalid/$TOKEN": true, "$CHIME_HOOK": true,
		"https://example.invalid/x": false, "https://example.invalid/x$": false, "https://example.invalid/$/x": false, "https://example.invalid/${}": false} {
		write(t, path, `{"notifications":{"webhook":{"url":"`+url+`"}}}`)
		if v := loadDelivery(t, "").Webhook; v == nil || v.UsesVariable != want {
			t.Errorf("%s: %+v", url, v)
		}
	}
}

func TestWebhookFirstEnableInOneSave(t *testing.T) {
	path := setup(t)
	v := saveDelivery(t, "", change("webhook.preset", `"slack"`), change("webhook.url", `"https://example.invalid/x"`), change("webhook.enabled", "true"))
	if v.Webhook == nil || !v.Webhook.Enabled || v.Webhook.Preset != "slack" || v.Webhook.Address != "https://example.invalid/…" {
		t.Fatalf("webhook %+v", v.Webhook)
	}
	if got := at(decode(t, readFile(t, path)), "notifications", "webhook", "url"); got != "https://example.invalid/x" {
		t.Fatalf("stored %v", got)
	}
}

func TestWebhookEnvNameStoredRaw(t *testing.T) {
	path := setup(t)
	t.Setenv("CHIME_HOOK", "")
	v := saveDelivery(t, "", change("webhook.url", `"${CHIME_HOOK}"`), change("webhook.chatId", `"42"`), change("webhook.preset", `"telegram"`), change("webhook.enabled", "true"))
	if v.Webhook.Address != "${CHIME_HOOK}" || !v.Webhook.UsesVariable || v.Webhook.ChatID != "42" {
		t.Errorf("webhook %+v", v.Webhook)
	}
	stored := decode(t, readFile(t, path))
	if at(stored, "notifications", "webhook", "url") != "${CHIME_HOOK}" || at(stored, "notifications", "webhook", "chat_id") != "42" {
		t.Fatalf("stored %v", at(stored, "notifications", "webhook"))
	}
}

func TestWebhookEnableRepairsEmptyPreset(t *testing.T) {
	path := setup(t)
	const stored = `{"notifications":{"webhook":{"preset":"","format":"","url":"https://example.invalid/x"}}}`
	write(t, path, stored)
	saveDelivery(t, "", change("webhook.enabled", "true"))
	w := at(decode(t, readFile(t, path)), "notifications", "webhook").(map[string]any)
	if at(w, "preset") != "custom" || at(w, "format") != "json" {
		t.Fatalf("stored %v", w)
	}
	// Schema 2 reads the stored empty strings as they are; a chosen value wins.
	write(t, path, `{"schemaVersion":2,`+stored[1:])
	saveDelivery(t, "", change("webhook.enabled", "true"), change("webhook.preset", `"slack"`))
	w = at(decode(t, readFile(t, path)), "notifications", "webhook").(map[string]any)
	if at(w, "preset") != "slack" || at(w, "format") != "json" {
		t.Fatalf("stored %v", w)
	}
}

func TestWebhookSaveKeepsHeaders(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"webhook":{"enabled":true,"preset":"slack","url":"https://example.invalid/x","headers":{"X-Made-Up":"1"},"payloadFields":{"a":{"b":2}}}}}`)
	before := at(decode(t, readFile(t, path)), "notifications", "webhook").(map[string]any)
	saveDelivery(t, "", change("webhook.preset", `"custom"`))
	before["preset"] = "custom"
	want, _ := json.Marshal(before)
	got, _ := json.Marshal(at(decode(t, readFile(t, path)), "notifications", "webhook"))
	if !bytes.Equal(got, want) {
		t.Fatalf("stored %s, want %s", got, want)
	}
}

func webhookEvent(t *testing.T, v Delivery, status string) WebhookEvent {
	t.Helper()
	for _, e := range v.Webhook.Events {
		if e.Status == status {
			return e
		}
	}
	t.Fatalf("no event %q in %+v", status, v.Webhook.Events)
	return WebhookEvent{}
}

func TestWebhookEventSwitch(t *testing.T) {
	path := setup(t)
	write(t, path, `{"statuses":{"question":{"enabled":false}}}`)
	v := loadDelivery(t, "")
	var statuses []string
	for _, e := range v.Webhook.Events {
		statuses = append(statuses, e.Status)
	}
	if want := append(Events("claude"), "agent_error", "agent_stopping"); !slices.Equal(statuses, want) {
		t.Fatalf("events %v, want %v", statuses, want)
	}
	if got := webhookEvent(t, v, "question"); got != (WebhookEvent{Status: "question", Enabled: true, EventOff: true}) {
		t.Errorf("question %+v", got)
	}
	for _, status := range []string{"task_complete", "agent_stopping"} {
		for _, on := range []bool{false, true} {
			value, _ := json.Marshal(on)
			v = saveDelivery(t, "", change("webhook.event."+status, string(value)))
			if got := webhookEvent(t, v, status); got != (WebhookEvent{Status: status, Enabled: on}) {
				t.Errorf("%+v, want enabled=%v", got, on)
			}
			stored := decode(t, readFile(t, path))
			if at(stored, "statuses", status, "webhook", "enabled") != on || at(stored, "statuses", status, "enabled") != nil {
				t.Errorf("stored %v", at(stored, "statuses", status))
			}
		}
	}
	refused(t, path, "", change("webhook.event.nope", "true"))
	refused(t, path, "", change("webhook.event.question", `"true"`))
}

func TestWebhookKeysOnlyForAll(t *testing.T) {
	path := setup(t)
	if v := loadDelivery(t, "codex"); v.Webhook != nil {
		t.Errorf("codex shows %+v", v.Webhook)
	}
	refused(t, path, "codex", change("webhook.enabled", "true"))
	refused(t, path, "codex", change("webhook.event.question", "false"))
	refused(t, path, "", DeliveryChange{Key: "webhook.enabled", Inherit: true})
	for _, c := range []DeliveryChange{change("webhook.preset", `"teams"`), change("webhook.format", `"xml"`), change("webhook.url", "null"), change("webhook.chatId", "42")} {
		refused(t, path, "", c)
	}
}

// A save the engine itself refuses, while an address is stored, must say nothing of the address: neither in
// the reason put in front, nor in the error that is returned.
func TestRefusalHoldsNoPartOfTheAddress(t *testing.T) {
	for name, c := range map[string]struct {
		stored, agent string
		change        DeliveryChange
	}{
		// ApplyEdits refuses the file as it stands, and refusal() explains why.
		"schema 2 upgrade": {`{"notifications":{"webhook":{"enabled":true,"preset":"","url":"` + hookURL + `"}}}`, "claude", change("teamMode", `"never"`)},
		// "${}" expands to nothing, which the engine refuses once enabled: a bare ConfigInvalid, with the old address stored.
		"empty variable name": {`{"notifications":{"webhook":{"enabled":true,"url":"` + hookURL + `"}}}`, "", change("webhook.url", `"${}"`)},
	} {
		t.Run(name, func(t *testing.T) {
			path := setup(t)
			write(t, path, c.stored)
			err := refused(t, path, c.agent, c.change)
			if err == nil {
				return
			}
			var ce *config.Error
			if !errors.As(err, &ce) {
				t.Fatalf("not the engine's refusal: %v", err)
			}
			if ce.Code != config.ConfigInvalid {
				t.Errorf("code %s", ce.Code)
			}
			for _, part := range []string{"secret", "services", "token", "u:", "example.invalid", "https"} {
				if strings.Contains(err.Error(), part) || strings.Contains(fmt.Sprintf("%v %+v", err, ce), part) {
					t.Errorf("the refusal holds %q: %v", part, err)
				}
			}
		})
	}
}
