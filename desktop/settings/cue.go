package settings

import (
	"fmt"
	"slices"

	"github.com/777genius/agent-notifications/internal/config"
)

// Observer agents have switches only: the OS default cue and a fixed title.

type Cue struct {
	Status              string
	Enabled, Overridden bool
}

type CueView struct {
	Agent, Path, Revision              string
	DesktopEnabled, SystemSound        bool // SystemSound is cfg.IsSystemSoundEnabled()
	DesktopOverridden, SoundOverridden bool
	ReadOnly                           string // why saving is unavailable; "" means editable
	Events                             []Cue
}

type CueChange struct {
	Status      string // "" for the two master switches
	Field       string // "enabled" | "sound"
	On, Inherit bool
}

var cueEvents = map[string][]string{
	"opencode": {"task_complete", "question", "permission_request", "opencode_error"},
	"cursor":   {"agent_stopping"},
}

// CueEvents lists the events an observer agent reports.
func CueEvents(agent string) []string { return slices.Clone(cueEvents[agent]) }

func cueView(agent, path string, cfg *config.Config) CueView {
	v := CueView{Agent: agent, Path: path, DesktopEnabled: cfg.Notifications.Desktop.Enabled, SystemSound: cfg.IsSystemSoundEnabled()}
	for _, status := range CueEvents(agent) {
		v.Events = append(v.Events, Cue{Status: status, Enabled: cfg.IsStatusEnabled(status) && desktopOn(cfg, status)})
	}
	return v
}

// cueEdits turns switch changes into the boolean leaves to set. Switching on
// sets only the leaves that keep the switch off; switching off sets one.
// Inherit is refused: a file without agent profiles has nothing to inherit.
func cueEdits(agent string, cfg *config.Config, changes []CueChange) (map[string]bool, error) {
	set := map[string]bool{}
	desktop := cfg.Notifications.Desktop
	for _, c := range changes {
		switch {
		case c.Inherit:
			return nil, fmt.Errorf("inherit is not supported for agent %q", agent)
		case c.Status == "" && c.Field == "enabled":
			set["/notifications/desktop/enabled"] = c.On
		case c.Status == "" && c.Field == "sound":
			if !c.On {
				set["/notifications/desktop/systemSound"] = false
				continue
			}
			if !desktop.Sound {
				set["/notifications/desktop/sound"] = true
			}
			if desktop.SystemSound == nil || !*desktop.SystemSound {
				set["/notifications/desktop/systemSound"] = true
			}
		case c.Field == "enabled" && slices.Contains(CueEvents(agent), c.Status):
			leaf := "/statuses/" + c.Status
			if !c.On {
				set[leaf+"/enabled"] = false
				continue
			}
			if !cfg.IsStatusEnabled(c.Status) {
				set[leaf+"/enabled"] = true
			}
			if !desktopOn(cfg, c.Status) {
				set[leaf+"/desktop/enabled"] = true
			}
		default:
			return nil, fmt.Errorf("unsupported setting %q of %q for agent %q", c.Field, c.Status, agent)
		}
	}
	return set, nil
}
