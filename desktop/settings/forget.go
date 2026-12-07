package settings

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/777genius/agent-notifications/internal/config"
)

// forgettable are the agents whose profile the engine's editor accepts.
var forgettable = []string{"claude", "codex", "qoder", "pi", "cursor", "gemini", "antigravity"}

// Forget removes every leaf of the agent's profile from the shared file in one
// edit, so the agent falls back to the shared settings. root is the one Load
// and Save get. The file is read at its revision; a changed file conflicts. An
// agent without a profile, an absent file or a profile without leaves writes
// nothing. A leaf the editor refuses (an unknown key) fails the whole edit.
func Forget(root, agent string) (err error) {
	defer func() { err = readable(err) }()
	if !slices.Contains(forgettable, agent) {
		return nil
	}
	env := config.SnapshotEnv()
	v, d, _, err := read(env, root, agent)
	var ce *config.Error
	if errors.As(err, &ce) && ce.Code == config.ConfigMissing {
		return nil
	}
	if err != nil {
		return err
	}
	var doc struct {
		Agents map[string]any `json:"agents"`
	}
	if err := json.Unmarshal(d.Bytes(), &doc); err != nil {
		return err
	}
	profile, ok := doc.Agents[agent]
	if !ok {
		return nil
	}
	remove := leaves("/agents/"+agent, profile)
	if len(remove) == 0 {
		return nil
	}
	// Arrays (suppressFilters) are leaves: the editor takes them whole.
	return apply(env, root, v.Path, d, config.Edits{Remove: remove, AllowAgents: true}, false, "")
}

// leaves lists the JSON pointers of the values under v that are not objects.
func leaves(prefix string, v any) []string {
	obj, ok := v.(map[string]any)
	if !ok {
		return []string{prefix}
	}
	var out []string
	for key, child := range obj {
		out = append(out, leaves(prefix+"/"+strings.NewReplacer("~", "~0", "/", "~1").Replace(key), child)...)
	}
	slices.Sort(out)
	return out
}
