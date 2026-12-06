package settings

import (
	"encoding/json"
	"strconv"

	"github.com/777genius/agent-notifications/internal/config"
)

// Cursor's engine reads the settings file recorded at its setup, which need not
// be the shared one. The app edits only that file's agents.cursor profile.

type CursorSource struct{ Config, RuntimeRoot string }

// LoadCursor returns the switches Cursor follows. A missing file is an error.
func LoadCursor(src CursorSource) (CueView, error) {
	v, _, _, err := readCues("cursor", fileEnv(src.Config), src.Config, src.RuntimeRoot)
	return v, readable(err)
}

// SaveCursor applies changes to the file read at revision, as Save does.
func SaveCursor(src CursorSource, revision string, changes []CueChange) (CueView, error) {
	return saveCues("cursor", fileEnv(src.Config), src.Config, src.RuntimeRoot, revision, changes)
}

// saveCues edits the agents.<agent> profile of the file env selects, as read at revision.
func saveCues(agent string, env config.EnvSnapshot, path, root, revision string, changes []CueChange) (_ CueView, err error) {
	defer func() { err = readable(err) }()
	v, d, cfg, err := readCues(agent, env, path, root)
	if err != nil {
		return CueView{}, err
	}
	if v.Revision != revision {
		return CueView{}, &config.Error{Code: config.ConfigConflict, Path: v.Path}
	}
	set, remove, err := cueEdits(agent, "/agents/"+agent, cfg, changes)
	if err != nil {
		return CueView{}, err
	}
	edits := config.Edits{Set: map[string]json.RawMessage{}, Remove: remove, AllowAgents: true}
	for pointer, on := range set {
		edits.Set[pointer] = json.RawMessage(strconv.FormatBool(on))
	}
	if err := apply(env, root, v.Path, d, edits, true, ""); err != nil {
		return CueView{}, err
	}
	v, _, _, err = readCues(agent, env, path, root)
	return v, err
}

// fileEnv selects the recorded file. It is set even when empty, which is
// refused, so that a missing path never falls back to the shared file.
func fileEnv(file string) config.EnvSnapshot {
	env := config.SnapshotEnv()
	env.Vars[config.OverrideEnv] = file
	return env
}

// readCues reads the switches of agent from the file env selects. An empty path
// is named by the file read.
func readCues(agent string, env config.EnvSnapshot, path, root string) (CueView, config.Document, *config.Config, error) {
	file, d, cfg, err := read(env, root, agent)
	if err != nil {
		return CueView{}, d, nil, err
	}
	if path == "" {
		path = file.Path
	}
	v := cueView(agent, path, cfg)
	v.Revision = file.Revision
	profile, _ := lookup(json.RawMessage(d.Bytes()), "agents", agent)
	// Overridden means Inherit has a leaf to remove.
	has := func(keys ...string) bool {
		_, ok := lookup(profile, keys...)
		return ok
	}
	v.DesktopOverridden = has("notifications", "desktop", "enabled")
	v.SoundOverridden = has("notifications", "desktop", "sound") || has("notifications", "desktop", "systemSound")
	for i, e := range v.Events {
		v.Events[i].Overridden = has("statuses", e.Status, "enabled") || has("statuses", e.Status, "desktop", "enabled")
	}
	return v, d, cfg, nil
}
