package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/777genius/agent-notifications/internal/config"
)

// Webhook is the Delivery page's view of the shared webhook. It never holds the
// stored address, which is a secret.
type Webhook struct {
	Enabled                bool
	Preset, Format, ChatID string
	Address                string // masked; "" when none is stored
	UsesVariable           bool   // the engine would expand something in the stored address: ${NAME} or $NAME
	Events                 []WebhookEvent
}

type WebhookEvent struct {
	Status            string
	Enabled, EventOff bool // EventOff: statuses.<x>.enabled is false, so nothing is sent
}

const webhookPrefix = "/notifications/webhook/"

// webhookFields maps a change key to its leaf under notifications/webhook.
var webhookFields = map[string]struct {
	leaf  string
	valid func(string) bool
}{
	"webhook.enabled": {"enabled", isBool},
	"webhook.preset":  {"preset", oneOf(`"slack"`, `"discord"`, `"telegram"`, `"lark"`, `"custom"`)},
	"webhook.format":  {"format", oneOf(`"json"`, `"text"`)},
	"webhook.url":     {"url", isString},
	"webhook.chatId":  {"chat_id", isString},
}

func isString(v string) bool { return strings.HasPrefix(v, `"`) && json.Valid([]byte(v)) }

// webhookEvents adds what Qoder and Cursor CLI send to Claude Code's events.
func webhookEvents() []string { return append(Events("claude"), "agent_error", "agent_stopping") }

// webhookTarget returns the settings path a webhook change key writes.
func webhookTarget(key string) (pointer string, valid func(string) bool, ok bool) {
	if status, found := strings.CutPrefix(key, "webhook.event."); found {
		return "/statuses/" + status + "/webhook/enabled", isBool, slices.Contains(webhookEvents(), status)
	}
	f, ok := webhookFields[key]
	return webhookPrefix + f.leaf, f.valid, ok
}

func webhookView(raw json.RawMessage, cfg *config.Config) *Webhook {
	w := cfg.Notifications.Webhook
	// cfg's address has its variables expanded, so read the stored one.
	var address string
	if b, ok := lookup(raw, "notifications", "webhook", "url"); ok {
		_ = json.Unmarshal(b, &address)
	}
	v := &Webhook{Enabled: w.Enabled, Preset: w.Preset, Format: w.Format, ChatID: w.ChatID,
		Address: maskAddress(address), UsesVariable: usesVariable(address)}
	for _, status := range webhookEvents() {
		v.Events = append(v.Events, WebhookEvent{Status: status, Enabled: channelOn(cfg.Statuses[status].Webhook), EventOff: !cfg.IsStatusEnabled(status)})
	}
	return v
}

// variable is one whole variable name, as ${NAME} or $NAME.
var variable = regexp.MustCompile(`\$(?:\{[A-Za-z_][A-Za-z0-9_]*\}|[A-Za-z_][A-Za-z0-9_]*)`)

// usesVariable reports whether the engine expands anything in s: it runs
// os.ExpandEnv over the address, so a lone $ is left alone and $NAME is not.
func usesVariable(s string) bool {
	found := false
	os.Expand(s, func(string) string { found = true; return "" })
	return found
}

// plainHost is a host name or bracketed IPv6 address without a zone, and an
// optional port. url.Parse accepts much more, which may be a pasted secret.
var plainHost = regexp.MustCompile(`^(?:[A-Za-z0-9.-]+|\[[0-9A-Fa-f.]*:[0-9A-Fa-f:.]*\])(?::[0-9]*)?$`)

// maskAddress keeps the http(s) scheme and host of a stored address, or the whole
// of one that is only a variable name. Any other part may be the secret.
func maskAddress(raw string) string {
	if raw == "" || variable.FindString(raw) == raw {
		return raw
	}
	// An @ with no user part means a / ? or # came first: what shows as the host may be the secret.
	if u, err := url.Parse(raw); err == nil && (u.Scheme == "http" || u.Scheme == "https") && plainHost.MatchString(u.Host) && (u.User != nil || !strings.Contains(raw, "@")) {
		return u.Scheme + "://" + u.Host + "/…"
	}
	return "…"
}

// finishWebhook adds to set what enabling needs, then explains the refusals that
// ApplyEdits would answer with a bare ConfigInvalid.
func finishWebhook(raw json.RawMessage, w config.WebhookConfig, set map[string]json.RawMessage) error {
	if string(bytes.TrimSpace(set[webhookPrefix+"enabled"])) == "true" {
		for leaf, value := range map[string]string{"preset": `"custom"`, "format": `"json"`} {
			// Raw, because a schema 1 file reads a stored "" as the default.
			stored, _ := lookup(raw, "notifications", "webhook", leaf)
			if _, chosen := set[webhookPrefix+leaf]; !chosen && string(bytes.TrimSpace(stored)) == `""` {
				set[webhookPrefix+leaf] = json.RawMessage(value)
			}
		}
	}
	for pointer, value := range set { // w becomes the webhook as it would be saved
		if leaf, ok := strings.CutPrefix(pointer, webhookPrefix); ok {
			if err := json.Unmarshal(fmt.Appendf(nil, `{%q:%s}`, leaf, value), &w); err != nil {
				return err
			}
		}
	}
	switch {
	case !w.Enabled:
		return nil
	case w.URL == "":
		return errors.New("Enter the webhook address before turning webhooks on.")
	case w.Preset == "telegram" && w.ChatID == "":
		return errors.New("Telegram also needs a chat ID.")
	case w.Preset == "custom" && w.Format == "text" && len(w.PayloadFields) > 0:
		return errors.New("The custom service with text format can't use the payload fields in the settings file.")
	}
	return nil
}
