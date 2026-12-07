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
	"gemini":   {"task_complete", "permission_request"},
	// Antigravity reports only a finished task: nothing on cancel or failure.
	"antigravity": {"task_complete"},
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

// cueEdits turns switch changes into the boolean leaves under prefix to set and
// to remove. Switching on sets only the leaves that keep the switch off;
// switching off sets one. Inherit removes the switch's leaves from the profile
// at prefix; without a prefix there is nothing to inherit, and it is refused.
func cueEdits(agent, prefix string, cfg *config.Config, changes []CueChange) (set map[string]bool, remove []string, err error) {
	set = map[string]bool{}
	desktop := cfg.Notifications.Desktop
	master, sound, systemSound := prefix+"/notifications/desktop/enabled", prefix+"/notifications/desktop/sound", prefix+"/notifications/desktop/systemSound"
	for _, c := range changes {
		switch {
		case c.Inherit && prefix == "":
			return nil, nil, fmt.Errorf("inherit is not supported for agent %q", agent)
		case c.Status == "" && c.Field == "enabled":
			if c.Inherit {
				remove = append(remove, master)
				continue
			}
			set[master] = c.On
		case c.Status == "" && c.Field == "sound":
			if c.Inherit {
				remove = append(remove, sound, systemSound)
				continue
			}
			if !c.On {
				set[systemSound] = false
				continue
			}
			if !desktop.Sound {
				set[sound] = true
			}
			if desktop.SystemSound == nil || !*desktop.SystemSound {
				set[systemSound] = true
			}
		case c.Field == "enabled" && slices.Contains(CueEvents(agent), c.Status):
			event := prefix + "/statuses/" + c.Status
			enabled, desktopEnabled := event+"/enabled", event+"/desktop/enabled"
			if c.Inherit {
				remove = append(remove, enabled, desktopEnabled)
				continue
			}
			if !c.On {
				set[enabled] = false
				continue
			}
			if !cfg.IsStatusEnabled(c.Status) {
				set[enabled] = true
			}
			if !desktopOn(cfg, c.Status) {
				set[desktopEnabled] = true
			}
		default:
			return nil, nil, fmt.Errorf("unsupported setting %q of %q for agent %q", c.Field, c.Status, agent)
		}
	}
	return set, remove, nil
}
