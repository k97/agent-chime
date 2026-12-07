// Package settings reads and saves the shared notification settings file for
// the app screens. Every write goes through config.ApplyEdits with the revision
// the caller read, and values are stored raw.
package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/777genius/agent-notifications/internal/config"
)

type Event struct {
	Status, Title, Sound string
	// Enabled is the row switch: the event's own switches, statuses.<x>.enabled
	// and statuses.<x>.desktop.enabled, are both on. It leaves out the desktop
	// master switch, View.DesktopEnabled; while that is off nothing notifies.
	Enabled                  bool
	Overridden, SoundMissing bool
}

type View struct {
	Path, Source, Revision, Agent string // Agent "" means all agents
	DesktopEnabled, SoundEnabled  bool
	Volume                        float64
	DesktopOverridden             map[string]bool // keys "enabled", "sound", "volume"
	Events                        []Event
}

type Change struct {
	Status  string // "" for desktop-wide fields
	Field   string // "sound" | "title" | "enabled" | "volume"
	Value   json.RawMessage
	Inherit bool // remove the agent override
}

// The events each agent's engine honours. Pi reads the file recorded at its
// setup (LoadIn); the others here read the shared one. Cursor and OpenCode have
// switches only (CueView).
var agentEvents = map[string][]string{
	"claude": {"task_complete", "review_complete", "question", "plan_ready", "session_limit_reached", "api_error", "api_error_overloaded", "permission_request"},
	"codex":  {"task_complete", "question", "permission_request", "session_limit_reached", "api_error", "api_error_overloaded"},
	"pi":     {"task_complete", "question", "api_error"},
	"qoder":  {"task_complete", "question", "permission_request", "plan_ready", "agent_error", "api_error_overloaded"},
}

// qoderCues are the only sounds the Qoder package ships
// (internal/qoderpackage/build.go:166-172).
var qoderCues = []string{"task-complete.mp3", "review-complete.mp3", "question.mp3", "plan-ready.mp3", "error.mp3"}

var desktopFields = []string{"enabled", "sound", "volume"}

var applyEdits = config.ApplyEdits // tests change the file in between

// Events lists the events an agent supports; "" returns Claude's.
func Events(agent string) []string {
	if agent == "" {
		agent = "claude"
	}
	return slices.Clone(agentEvents[agent])
}

// Load creates the settings file when absent (refusing to shadow unimported
// bundle settings) and returns the view for agent ("" for all agents).
func Load(root, agent string) (_ View, err error) {
	defer func() { err = readable(err) }()
	if err := checkAgent(agent); err != nil {
		return View{}, err
	}
	_, legacy := config.ConsumerContext(root)
	if _, err := config.EnsureInitialized(context.Background(), config.InitRequest{Env: config.SnapshotEnv(), Assets: config.ValidationAssets(root), Legacy: legacy}); err != nil {
		return View{}, err
	}
	v, _, _, err := read(config.SnapshotEnv(), root, agent)
	return v, err
}

// Peek is Load without creating the settings file, for diagnostics.
func Peek(root, agent string) (_ View, err error) {
	defer func() { err = readable(err) }()
	if err := checkAgent(agent); err != nil {
		return View{}, err
	}
	v, _, _, err := read(config.SnapshotEnv(), root, agent)
	return v, err
}

// Save applies changes to the file read at revision and returns the new view.
// A stale revision fails with config.ConfigConflict and writes nothing. A null
// value is refused; Inherit removes the agent's override instead.
//
// Volume and sound (D11): a volume of 0 writes only sound=false and keeps the
// stored volume, so turning sound back on restores the old level. A volume
// above 0 also writes sound=true when sound is off. Setting sound never
// changes the volume.
//
// An event's "enabled" is its row switch (see Event.Enabled), not whether it
// notifies while the desktop master switch is off. Switching it on sets only
// the event's own leaves that keep it off (statuses.<x>.enabled and
// statuses.<x>.desktop.enabled); switching it off sets statuses.<x>.enabled;
// Inherit removes both.
func Save(root, agent, revision string, changes []Change) (View, error) {
	return saveWith(config.SnapshotEnv(), root, agent, revision, "save for all agents or ", changes)
}

// LoadIn is Load for an agent whose engine reads file, which need not be the
// shared one. It never creates it.
func LoadIn(file, root, agent string) (_ View, err error) {
	defer func() { err = readable(err) }()
	if err := checkAgent(agent); err != nil {
		return View{}, err
	}
	v, _, _, err := read(fileEnv(file), root, agent)
	return v, missingPiFile(err)
}

// SaveIn is Save for the file LoadIn reads.
func SaveIn(file, root, agent, revision string, changes []Change) (View, error) {
	v, err := saveWith(fileEnv(file), root, agent, revision, "", changes)
	return v, missingPiFile(err)
}

// missingPiFile says in plain words that Pi's file is absent: Pi then runs on
// its defaults, and config.ApplyEdits never creates a file.
func missingPiFile(err error) error {
	var ce *config.Error
	if errors.As(err, &ce) && ce.Code == config.ConfigMissing {
		return fmt.Errorf("Pi has no settings file yet, so it uses the defaults. This app only changes an existing file: %s.", ce.Path)
	}
	return err
}

func saveWith(env config.EnvSnapshot, root, agent, revision, otherwise string, changes []Change) (_ View, err error) {
	defer func() { err = readable(err) }()
	if err := checkAgent(agent); err != nil {
		return View{}, err
	}
	v, d, cfg, err := read(env, root, agent)
	if err != nil {
		return View{}, err
	}
	if d.Revision() != revision {
		return View{}, &config.Error{Code: config.ConfigConflict, Path: v.Path}
	}
	prefix := ""
	if agent != "" {
		prefix = "/agents/" + agent
	}
	edits := config.Edits{Set: map[string]json.RawMessage{}, AllowAgents: true}
	for _, c := range changes {
		var pointer string
		switch {
		case c.Status == "" && slices.Contains(desktopFields, c.Field):
			pointer = prefix + "/notifications/desktop/" + c.Field
		case slices.Contains(Events(agent), c.Status) && slices.Contains([]string{"sound", "title", "enabled"}, c.Field):
			pointer = prefix + "/statuses/" + c.Status + "/" + c.Field
		default:
			return View{}, fmt.Errorf("unsupported setting %q of %q for agent %q", c.Field, c.Status, agent)
		}
		desktopLeaf := prefix + "/statuses/" + c.Status + "/desktop/enabled"
		if c.Inherit {
			if agent == "" {
				return View{}, fmt.Errorf("inherit needs an agent")
			}
			edits.Remove = append(edits.Remove, pointer)
			if c.Status != "" && c.Field == "enabled" {
				edits.Remove = append(edits.Remove, desktopLeaf)
			}
			continue
		}
		value := bytes.TrimSpace(c.Value)
		if string(value) == "null" {
			return View{}, fmt.Errorf("%s must not be null", c.Field)
		}
		switch {
		case c.Status == "" && c.Field == "volume":
			var volume float64
			if json.Unmarshal(value, &volume) != nil {
				return View{}, fmt.Errorf("volume must be a number, got %s", c.Value)
			}
			sound := prefix + "/notifications/desktop/sound"
			if volume == 0 { // D11: 0% turns sound off and keeps the stored volume
				edits.Set[sound] = json.RawMessage("false")
				continue
			}
			if !v.SoundEnabled {
				edits.Set[sound] = json.RawMessage("true")
			}
		case c.Field == "enabled" && c.Status != "" && string(value) == "true":
			if !cfg.IsStatusEnabled(c.Status) {
				edits.Set[pointer] = value
			}
			if !desktopOn(cfg, c.Status) {
				edits.Set[desktopLeaf] = value
			}
			continue
		}
		edits.Set[pointer] = c.Value
	}
	if err := apply(env, root, v.Path, d, edits, agent != "", otherwise); err != nil {
		return View{}, err
	}
	v, _, _, err = read(env, root, agent)
	return v, err
}

// apply writes edits to d, the file at path as read from env. profile says the
// edits are an agent's, so setting one upgrades a schema 1 file. otherwise is the
// advice offered besides fixing the file, when that upgrade is refused.
func apply(env config.EnvSnapshot, root, path string, d config.Document, edits config.Edits, profile bool, otherwise string) error {
	raw := json.RawMessage(d.Bytes())
	upgrade := config.Edits{Set: map[string]json.RawMessage{}, AllowAgents: true}
	if profile && d.SchemaVersion() == 1 && len(edits.Set) > 0 {
		upgrade.Set["/schemaVersion"] = json.RawMessage("2")
		// Schema 1 reads a stored volume 0 as full volume; schema 2 as silence.
		var volume float64
		if b, ok := lookup(raw, "notifications", "desktop", "volume"); ok && json.Unmarshal(b, &volume) == nil && volume == 0 {
			upgrade.Set["/notifications/desktop/volume"] = json.RawMessage("1")
		}
		maps.Copy(edits.Set, upgrade.Set)
	}
	// Ten backups, because Windows writes two per save.
	_, err := applyEdits(context.Background(), config.EditRequest{Env: env, Assets: config.ValidationAssets(root), ExpectRevision: d.Revision(), Edits: edits, KeepBackups: 10})
	var ce *config.Error
	if errors.As(err, &ce) && ce.Code == config.ConfigInvalid {
		if reason := refusal(root, d, upgrade, otherwise); reason != "" {
			return &shownError{reason: reason, path: path, err: err}
		}
	}
	return err
}

// refusal explains a ConfigInvalid save that the stored file causes, rather
// than the changed values. upgrade holds the schema 2 edits, if any.
func refusal(root string, d config.Document, upgrade config.Edits, otherwise string) string {
	var ce *config.Error
	if errors.As(d.ValidateEditable(), &ce) && ce.Pointer != "" {
		return fmt.Sprintf("the settings file has keys that differ only in case at %s: keep one spelling", ce.Pointer)
	}
	if len(upgrade.Set) == 0 {
		return ""
	}
	if field := emptyWebhookField(json.RawMessage(d.Bytes())); field != "" {
		return fmt.Sprintf("per-agent settings need settings schema 2, which refuses the enabled webhook's empty %q: set notifications.webhook.%s or turn the webhook off", field, field)
	}
	if _, err := config.ApplyRawEdits(d, upgrade, config.ValidationAssets(root)); err != nil {
		return "per-agent settings need settings schema 2, which refuses this file as it is: " + otherwise + "fix the file"
	}
	return ""
}

// shownError puts the reason and the raw path once in the message:
// config.Error quotes the path with %q, which doubles every backslash in a
// Windows path. errors.As still reaches the *config.Error.
type shownError struct {
	reason, path string
	err          error
}

func (e *shownError) Error() string {
	msg := e.path
	var ce *config.Error
	if errors.As(e.err, &ce) {
		msg += ": " + string(ce.Code)
		if ce.Offset > 0 {
			msg += fmt.Sprintf(" at byte %d", ce.Offset)
		}
	}
	if e.reason != "" {
		msg = e.reason + ": " + msg
	}
	return msg
}

func (e *shownError) Unwrap() error { return e.err }

// Readable is how every error leaves this package: a config.Error with a path
// is shown as the path and its code, not as the raw struct text.
func Readable(err error) error { return readable(err) }

func readable(err error) error {
	var se *shownError
	var ce *config.Error
	if !errors.As(err, &se) && errors.As(err, &ce) && ce.Path != "" {
		return &shownError{path: ce.Path, err: err}
	}
	return err
}

func checkAgent(agent string) error {
	if _, ok := agentEvents[agent]; agent != "" && !ok {
		return fmt.Errorf("unsupported agent %q", agent)
	}
	return nil
}

func read(env config.EnvSnapshot, root, agent string) (View, config.Document, *config.Config, error) {
	_, legacy := config.ConsumerContext(root)
	d, _, s, err := config.ReadDocumentSelection(config.ReadRequest{Env: env, Assets: config.ValidationAssets(root), Legacy: legacy, ReadSnapshot: config.ReadFileSnapshot})
	if err != nil {
		return View{}, d, nil, err
	}
	// A placeholder root keeps engine defaults for absent keys unexpanded.
	assets := config.ValidationAssets("${" + config.AssetRootPlaceholder + "}")
	assets.Agent = config.AgentID(agent)
	cfg, err := d.Effective(assets)
	if err != nil {
		return View{}, d, nil, err
	}
	desktop := cfg.Notifications.Desktop
	v := View{Path: s.Path, Source: s.Source, Revision: d.Revision(), Agent: agent,
		DesktopEnabled: desktop.Enabled, SoundEnabled: desktop.Sound, Volume: desktop.Volume,
		DesktopOverridden: map[string]bool{}}
	raw := json.RawMessage(d.Bytes())
	profile, _ := lookup(raw, "agents", agent) // nil for all agents
	for _, f := range desktopFields {
		_, v.DesktopOverridden[f] = lookup(profile, "notifications", "desktop", f)
	}
	for _, status := range Events(agent) {
		// Titles are never expanded, so the engine's value is the stored one.
		info := cfg.Statuses[status]
		e := Event{Status: status, Title: info.Title, Sound: info.Sound, Enabled: cfg.IsStatusEnabled(status) && desktopOn(cfg, status)}
		override, _ := lookup(profile, "statuses", status)
		e.Overridden = hasLeaf(override)
		b, ok := lookup(override, "sound")
		if !ok {
			b, ok = lookup(raw, "statuses", status, "sound")
		}
		if ok {
			_ = json.Unmarshal(b, &e.Sound) // raw, so placeholders stay unexpanded
		}
		e.SoundMissing = soundMissing(root, e.Sound) || agent == "qoder" && notQoderCue(e.Sound)
		v.Events = append(v.Events, e)
	}
	return v, d, cfg, nil
}

// desktopOn reports the event's own desktop switch, statuses.<x>.desktop.enabled.
func desktopOn(cfg *config.Config, status string) bool {
	return channelOn(cfg.Statuses[status].Desktop)
}

func channelOn(c *config.StatusChannelConfig) bool {
	return c == nil || c.Enabled == nil || *c.Enabled
}

// lookup follows keys through raw JSON as encoding/json reads it. Known field
// names match case-insensitively and duplicate objects merge, so the last
// spelling in document order that holds the rest of the path wins. A map entry
// (an agent or status name, matched exactly) is replaced whole by the last
// object holding it.
func lookup(raw json.RawMessage, keys ...string) (json.RawMessage, bool) {
	if len(keys) == 0 {
		return raw, true
	}
	matches := members(raw, keys[0])
	for i := len(matches) - 1; i >= 0; i-- {
		if rest := keys[1:]; len(rest) > 0 && (keys[0] == "agents" || keys[0] == "statuses") {
			if entry := members(matches[i], rest[0]); len(entry) > 0 {
				return lookup(entry[0], rest[1:]...)
			}
		} else if v, ok := lookup(matches[i], rest...); ok {
			return v, true
		}
	}
	return nil, false
}

// members returns the values of raw's keys that match key, in document order.
func members(raw json.RawMessage, key string) []json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	fold := slices.Contains([]string{"agents", "notifications", "desktop", "webhook", "statuses", "enabled", "sound", "systemSound", "volume", "preset", "format", "url", "chat_id",
		"notifyOnlyWhenUnfocused", "notifyDelaySeconds", "respectDisplaySleep", "clickToFocus", "replaceNotificationsPerSession", "terminalBell",
		"suppressForSubagents", "notifyOnSubagentStop", "suppressQuestionAfterTaskCompleteSeconds", "suppressQuestionAfterAnyNotificationSeconds",
		"notifyOnTextResponse", "notifyOnAgentInitiatedTurns", "teamMode", "suppressFilters"}, key)
	var out []json.RawMessage
	for dec.More() {
		t, err := dec.Token()
		var v json.RawMessage
		if err != nil || dec.Decode(&v) != nil {
			return out
		}
		if k := t.(string); k == key || fold && strings.EqualFold(k, key) {
			out = append(out, v)
		}
	}
	return out
}

// hasLeaf ignores the empty objects left behind when overrides are removed.
func hasLeaf(raw json.RawMessage) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return len(raw) > 0
	}
	for _, value := range obj {
		if hasLeaf(value) {
			return true
		}
	}
	return false
}

func soundMissing(root, sound string) bool {
	known := true
	path := os.Expand(sound, func(k string) string {
		if root != "" && (k == config.AssetRootPlaceholder || k == config.LegacyAssetRootPlaceholder) {
			return root
		}
		known = false
		return ""
	})
	if !known || !filepath.IsAbs(path) {
		return false
	}
	_, err := os.Stat(path)
	return errors.Is(err, os.ErrNotExist)
}

// notQoderCue reports a bundled sound that the Qoder package lacks.
func notQoderCue(sound string) bool {
	sound = filepath.ToSlash(sound) // engine defaults use the host separator
	for _, root := range []string{config.AssetRootPlaceholder, config.LegacyAssetRootPlaceholder} {
		if rest, ok := strings.CutPrefix(sound, "${"+root+"}/"); ok {
			name, ok := strings.CutPrefix(rest, "sounds/")
			return !ok || !slices.Contains(qoderCues, name)
		}
	}
	return false
}

// emptyWebhookField names an enabled webhook's explicitly empty preset or
// format: schema 1 defaults them, schema 2 rejects them.
func emptyWebhookField(raw json.RawMessage) string {
	enabled, _ := lookup(raw, "notifications", "webhook", "enabled")
	if !bytes.Equal(bytes.TrimSpace(enabled), []byte("true")) {
		return ""
	}
	for _, field := range []string{"preset", "format"} {
		if b, ok := lookup(raw, "notifications", "webhook", field); ok && bytes.Equal(bytes.TrimSpace(b), []byte(`""`)) {
			return field
		}
	}
	return ""
}
