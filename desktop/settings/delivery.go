package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/777genius/agent-notifications/internal/config"
)

// Delivery is the view of the Delivery page for one agent ("" for all agents).
type Delivery struct {
	Path, Revision, Agent string
	Fields                []Field
	Rules                 []config.SuppressFilter // agent "" only
	Webhook               *Webhook                // agent "" only
}

type Field struct {
	Key        string
	Value      json.RawMessage // the stored value, or the default; a stored delay above 25 stays as stored
	Overridden bool            // an agent tab has something for Use default to remove
}

// DeliveryChange sets one field, or removes the agent's override. For agent ""
// the keys "rule.add" (a config.SuppressFilter) and "rule.remove" (an index
// into the rules as the earlier changes left them) edit the mute rules, and the
// "webhook." keys edit the webhook.
type DeliveryChange struct {
	Key     string
	Value   json.RawMessage
	Inherit bool
}

type deliveryField struct {
	key             string
	leaves          []string // paths under notifications
	agents, systems []string // who obeys it
	value           func(*config.Config) any
	valid           func(string) bool
}

var (
	everyAgent = []string{"", "claude", "codex", "qoder", "pi"}
	notPi      = []string{"", "claude", "codex", "qoder"}
	claudeOnly = []string{"claude"}

	desktopSystems = []string{"darwin", "windows"}
	macOnly        = []string{"darwin"}
	windowsOnly    = []string{"windows"}
)

// maxDelaySeconds is the app's limit; the engine accepts any delay from 0.
const maxDelaySeconds = 25

// deliveryFields is in page order.
var deliveryFields = []deliveryField{
	{"onlyWhenUnfocused", []string{"notifyOnlyWhenUnfocused"}, everyAgent, desktopSystems,
		func(c *config.Config) any { return c.ShouldNotifyOnlyWhenUnfocused() }, isBool},
	{"delaySeconds", []string{"notifyDelaySeconds"}, notPi, desktopSystems,
		func(c *config.Config) any { return c.GetNotifyDelaySeconds() }, intUpTo(maxDelaySeconds)},
	{"muteWhenDisplaySleeps", []string{"respectDisplaySleep"}, everyAgent, macOnly,
		func(c *config.Config) any { return c.ShouldRespectDisplaySleep() }, isBool},
	// Qoder needs its own click consent, which this page does not grant.
	{"clickToFocus", []string{"desktop/clickToFocus"}, []string{"", "claude", "codex", "pi"}, macOnly,
		func(c *config.Config) any { return c.Notifications.Desktop.ClickToFocus }, isBool},
	{"replaceBanner", []string{"replaceNotificationsPerSession"}, everyAgent, macOnly,
		func(c *config.Config) any { return c.ShouldReplaceNotificationsPerSession() }, isBool},
	{"terminalBell", []string{"desktop/terminalBell"}, everyAgent, windowsOnly,
		func(c *config.Config) any { return c.IsTerminalBellEnabled() }, isBool},
	{"subagentAlerts", []string{"suppressForSubagents", "notifyOnSubagentStop"}, notPi, desktopSystems,
		func(c *config.Config) any {
			return !c.ShouldSuppressForSubagents() && c.Notifications.NotifyOnSubagentStop
		}, isBool},
	{"questionCooldownAfterTask", []string{"suppressQuestionAfterTaskCompleteSeconds"}, notPi, desktopSystems,
		func(c *config.Config) any { return c.GetSuppressQuestionAfterTaskCompleteSeconds() }, intUpTo(math.MaxInt)},
	{"questionCooldownAfterAny", []string{"suppressQuestionAfterAnyNotificationSeconds"}, notPi, desktopSystems,
		func(c *config.Config) any { return c.GetSuppressQuestionAfterAnyNotificationSeconds() }, intUpTo(math.MaxInt)},
	{"textReplyAlerts", []string{"notifyOnTextResponse"}, claudeOnly, desktopSystems,
		func(c *config.Config) any { return c.ShouldNotifyOnTextResponse() }, isBool},
	{"agentStartedAlerts", []string{"notifyOnAgentInitiatedTurns"}, claudeOnly, desktopSystems,
		func(c *config.Config) any { return c.ShouldNotifyOnAgentInitiatedTurns() }, isBool},
	{"teamMode", []string{"teamMode"}, claudeOnly, desktopSystems,
		func(c *config.Config) any { return c.GetTeamMode() }, oneOf(`"always"`, `"wait-all"`, `"never"`)},
}

func isBool(v string) bool { return v == "true" || v == "false" }

func oneOf(values ...string) func(string) bool {
	return func(v string) bool { return slices.Contains(values, v) }
}

func intUpTo(limit int) func(string) bool {
	return func(v string) bool {
		n, err := strconv.Atoi(v)
		return err == nil && n >= 0 && n <= limit
	}
}

func (f deliveryField) shown(agent, goos string) bool {
	return slices.Contains(f.agents, agent) && slices.Contains(f.systems, goos)
}

// DeliveryKeys lists the fields agent obeys on goos, in page order.
func DeliveryKeys(agent, goos string) (keys []string) {
	for _, f := range deliveryFields {
		if f.shown(agent, goos) {
			keys = append(keys, f.key)
		}
	}
	return keys
}

// LoadDelivery is Load for the Delivery page.
func LoadDelivery(root, agent, goos string) (Delivery, error) {
	if _, err := Load(root, agent); err != nil {
		return Delivery{}, err
	}
	v, _, _, err := readDelivery(config.SnapshotEnv(), root, agent, goos)
	return v, readable(err)
}

// SaveDelivery is Save for the Delivery page.
func SaveDelivery(root, agent, goos, revision string, changes []DeliveryChange) (Delivery, error) {
	return saveDeliveryWith(config.SnapshotEnv(), root, agent, goos, revision, "save for all agents or ", changes)
}

// LoadDeliveryIn is LoadDelivery for Pi's recorded file. It never creates it.
func LoadDeliveryIn(file, root, goos string) (Delivery, error) {
	v, _, _, err := readDelivery(fileEnv(file), root, "pi", goos)
	return v, readable(missingPiFile(err))
}

// SaveDeliveryIn is SaveDelivery for the file LoadDeliveryIn reads.
func SaveDeliveryIn(file, root, goos, revision string, changes []DeliveryChange) (Delivery, error) {
	v, err := saveDeliveryWith(fileEnv(file), root, "pi", goos, revision, "", changes)
	return v, missingPiFile(err)
}

func readDelivery(env config.EnvSnapshot, root, agent, goos string) (Delivery, config.Document, *config.Config, error) {
	file, d, cfg, err := read(env, root, agent)
	if err != nil {
		return Delivery{}, d, nil, err
	}
	v := Delivery{Path: file.Path, Revision: file.Revision, Agent: agent}
	profile, _ := lookup(json.RawMessage(d.Bytes()), "agents", agent) // nil for all agents
	for _, f := range deliveryFields {
		if !f.shown(agent, goos) {
			continue
		}
		value, err := json.Marshal(f.value(cfg))
		if err != nil {
			return Delivery{}, d, nil, err
		}
		field := Field{Key: f.key, Value: value}
		for _, leaf := range f.leaves {
			_, ok := lookup(profile, append([]string{"notifications"}, strings.Split(leaf, "/")...)...)
			field.Overridden = field.Overridden || ok
		}
		v.Fields = append(v.Fields, field)
	}
	if agent == "" {
		v.Rules = cfg.Notifications.SuppressFilters
		v.Webhook = webhookView(json.RawMessage(d.Bytes()), cfg)
	}
	return v, d, cfg, nil
}

func saveDeliveryWith(env config.EnvSnapshot, root, agent, goos, revision, otherwise string, changes []DeliveryChange) (_ Delivery, err error) {
	defer func() { err = readable(err) }()
	if err := checkAgent(agent); err != nil {
		return Delivery{}, err
	}
	v, d, cfg, err := readDelivery(env, root, agent, goos)
	if err != nil {
		return Delivery{}, err
	}
	if d.Revision() != revision {
		return Delivery{}, &config.Error{Code: config.ConfigConflict, Path: v.Path}
	}
	prefix := "/notifications/"
	if agent != "" {
		prefix = "/agents/" + agent + prefix
	}
	edits := config.Edits{Set: map[string]json.RawMessage{}, AllowAgents: true}
	// The raw entries, so that rules left alone keep their unknown keys.
	var rules []json.RawMessage
	if b, ok := lookup(json.RawMessage(d.Bytes()), "notifications", "suppressFilters"); ok {
		if err := json.Unmarshal(b, &rules); err != nil {
			return Delivery{}, err
		}
	}
	rulesChanged := false
	for _, c := range changes {
		if agent == "" && !c.Inherit && (c.Key == "rule.add" || c.Key == "rule.remove") {
			if rules, err = editRules(rules, c); err != nil {
				return Delivery{}, err
			}
			rulesChanged = true
			continue
		}
		if pointer, valid, ok := webhookTarget(c.Key); ok && agent == "" && !c.Inherit {
			if !valid(string(bytes.TrimSpace(c.Value))) {
				return Delivery{}, fmt.Errorf("unsupported value of %s", c.Key) // never the value: it may be the address
			}
			edits.Set[pointer] = c.Value
			continue
		}
		i := slices.IndexFunc(deliveryFields, func(f deliveryField) bool { return f.key == c.Key && f.shown(agent, goos) })
		if i < 0 {
			return Delivery{}, fmt.Errorf("unsupported setting %q for agent %q", c.Key, agent)
		}
		f := deliveryFields[i]
		if c.Inherit {
			if agent == "" {
				return Delivery{}, fmt.Errorf("inherit needs an agent")
			}
			for _, leaf := range f.leaves {
				edits.Remove = append(edits.Remove, prefix+leaf)
			}
			continue
		}
		value := string(bytes.TrimSpace(c.Value))
		if !f.valid(value) {
			return Delivery{}, fmt.Errorf("unsupported value of %s: %q", c.Key, value)
		}
		if c.Key != "subagentAlerts" {
			edits.Set[prefix+f.leaves[0]] = c.Value
			continue
		}
		// On sets only the leaves that keep it off; off sets one.
		suppress, notify := prefix+f.leaves[0], prefix+f.leaves[1]
		if value == "false" {
			edits.Set[notify] = c.Value
			continue
		}
		if cfg.ShouldSuppressForSubagents() {
			edits.Set[suppress] = json.RawMessage("false")
		}
		if !cfg.Notifications.NotifyOnSubagentStop {
			edits.Set[notify] = c.Value
		}
	}
	if rulesChanged {
		const pointer = "/notifications/suppressFilters"
		if len(rules) == 0 {
			edits.Remove = append(edits.Remove, pointer)
		} else if edits.Set[pointer], err = json.Marshal(rules); err != nil {
			return Delivery{}, err
		}
	}
	if err := finishWebhook(json.RawMessage(d.Bytes()), cfg.Notifications.Webhook, edits.Set); err != nil {
		return Delivery{}, err
	}
	if err := apply(env, root, v.Path, d, edits, agent != "", otherwise); err != nil {
		return Delivery{}, err
	}
	v, _, _, err = readDelivery(env, root, agent, goos)
	return v, err
}

func editRules(rules []json.RawMessage, c DeliveryChange) ([]json.RawMessage, error) {
	if c.Key == "rule.remove" {
		i, err := strconv.Atoi(string(bytes.TrimSpace(c.Value)))
		if err != nil || i < 0 || i >= len(rules) {
			return nil, fmt.Errorf("no mute rule %q", c.Value)
		}
		return slices.Delete(rules, i, i+1), nil
	}
	var rule config.SuppressFilter
	dec := json.NewDecoder(bytes.NewReader(c.Value))
	dec.DisallowUnknownFields()
	// Valid refuses what follows the first value, which the decoder would skip.
	if !json.Valid(c.Value) || dec.Decode(&rule) != nil || !rule.HasConditions() {
		return nil, fmt.Errorf("a mute rule is a status, git branch or folder condition and an optional name, got %q", c.Value)
	}
	b, err := json.Marshal(rule)
	return append(rules, b), err
}
