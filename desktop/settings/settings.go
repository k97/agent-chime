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
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/777genius/agent-notifications/internal/config"
)

type Event struct {
	Status, Title, Sound              string
	Enabled, Overridden, SoundMissing bool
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

// Plan section 2. Only the M1 agents are listed: Pi and Cursor read another
// file and OpenCode its own, so the shared file is the wrong place for them.
var agentEvents = map[string][]string{
	"claude": {"task_complete", "review_complete", "question", "plan_ready", "session_limit_reached", "api_error", "api_error_overloaded", "permission_request"},
	"codex":  {"task_complete", "question", "permission_request", "session_limit_reached", "api_error", "api_error_overloaded"},
}

var desktopFields = []string{"enabled", "sound", "volume"}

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
	v, _, err := read(root, agent)
	return v, err
}

// Save applies changes to the file read at revision and returns the new view.
// A stale revision fails with config.ConfigConflict and writes nothing.
func Save(root, agent, revision string, changes []Change) (_ View, err error) {
	defer func() { err = readable(err) }()
	if err := checkAgent(agent); err != nil {
		return View{}, err
	}
	v, d, err := read(root, agent)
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
		if c.Inherit {
			if agent == "" {
				return View{}, fmt.Errorf("inherit needs an agent")
			}
			edits.Remove = append(edits.Remove, pointer)
			continue
		}
		if c.Status == "" && c.Field == "volume" {
			var volume *float64 // null must not read as 0%
			if json.Unmarshal(c.Value, &volume) != nil || volume == nil {
				return View{}, fmt.Errorf("volume must be a number, got %s", c.Value)
			}
			sound := prefix + "/notifications/desktop/sound"
			if *volume == 0 { // D11: 0% turns sound off and keeps the stored volume
				edits.Set[sound] = json.RawMessage("false")
				continue
			}
			if !v.SoundEnabled {
				edits.Set[sound] = json.RawMessage("true")
			}
		}
		edits.Set[pointer] = c.Value
	}
	raw := json.RawMessage(d.Bytes())
	upgrade := agent != "" && d.SchemaVersion() == 1 && len(edits.Set) > 0
	if upgrade {
		edits.Set["/schemaVersion"] = json.RawMessage("2")
		// Schema 1 reads a stored volume 0 as full volume; schema 2 as silence.
		var volume float64
		if b, ok := lookup(raw, "notifications", "desktop", "volume"); ok && json.Unmarshal(b, &volume) == nil && volume == 0 {
			edits.Set["/notifications/desktop/volume"] = json.RawMessage("1")
		}
	}
	_, err = config.ApplyEdits(context.Background(), config.EditRequest{Env: config.SnapshotEnv(), Assets: config.ValidationAssets(root), ExpectRevision: revision, Edits: edits})
	var ce *config.Error
	if upgrade && errors.As(err, &ce) && ce.Code == config.ConfigInvalid {
		if field := emptyWebhookField(raw); field != "" {
			return View{}, fmt.Errorf("per-agent settings need settings schema 2, which refuses the enabled webhook's empty %q: set notifications.webhook.%s or turn the webhook off: %w", field, field, err)
		}
	}
	if err != nil {
		return View{}, err
	}
	v, _, err = read(root, agent)
	return v, err
}

// readable puts the raw path first: config.Error quotes it with %q, which
// doubles every backslash in a Windows path. errors.As still reaches it.
func readable(err error) error {
	var ce *config.Error
	if errors.As(err, &ce) && ce.Path != "" {
		return fmt.Errorf("%s: %w", ce.Path, err)
	}
	return err
}

func checkAgent(agent string) error {
	if _, ok := agentEvents[agent]; agent != "" && !ok {
		return fmt.Errorf("unsupported agent %q", agent)
	}
	return nil
}

func read(root, agent string) (View, config.Document, error) {
	_, legacy := config.ConsumerContext(root)
	d, _, s, err := config.ReadDocumentSelection(config.ReadRequest{Env: config.SnapshotEnv(), Assets: config.ValidationAssets(root), Legacy: legacy, ReadSnapshot: config.ReadFileSnapshot})
	if err != nil {
		return View{}, d, err
	}
	// A placeholder root keeps engine defaults for absent keys unexpanded.
	assets := config.ValidationAssets("${" + config.AssetRootPlaceholder + "}")
	assets.Agent = config.AgentID(agent)
	cfg, err := d.Effective(assets)
	if err != nil {
		return View{}, d, err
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
		info := cfg.Statuses[status]
		e := Event{Status: status, Title: info.Title, Sound: info.Sound, Enabled: cfg.IsStatusEnabled(status)}
		override, _ := lookup(profile, "statuses", status)
		e.Overridden = hasLeaf(override)
		for field, out := range map[string]*string{"title": &e.Title, "sound": &e.Sound} {
			b, ok := lookup(override, field)
			if !ok {
				b, ok = lookup(raw, "statuses", status, field)
			}
			if ok {
				_ = json.Unmarshal(b, out)
			}
		}
		e.SoundMissing = soundMissing(root, e.Sound)
		v.Events = append(v.Events, e)
	}
	return v, d, nil
}

// lookup follows keys through raw JSON. Known field names match case
// insensitively, as the engine reads them; agent and status names exactly.
func lookup(raw json.RawMessage, keys ...string) (json.RawMessage, bool) {
	for _, k := range keys {
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) != nil {
			return nil, false
		}
		next, ok := obj[k]
		if !ok && slices.Contains([]string{"agents", "notifications", "desktop", "webhook", "statuses", "enabled", "sound", "title", "volume", "preset", "format"}, k) {
			for name, value := range obj {
				if strings.EqualFold(name, k) {
					next, ok = value, true
				}
			}
		}
		if !ok {
			return nil, false
		}
		raw = next
	}
	return raw, true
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
