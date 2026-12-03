package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

// Windows plugin JSON remains an adapter concern. Replace only the exact
// shipped sh handler or our exact exec handler; retain every foreign field.
func prepareRuntimeHooks(path, exe string, remove bool) ([]installruntime.File, error) {
	before, err := installruntime.Fingerprint(path)
	if err != nil || !before.Exists {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return nil, fmt.Errorf("invalid Windows hooks object")
	}
	events := map[string]json.RawMessage{}
	if raw, ok := root["hooks"]; ok {
		if json.Unmarshal(raw, &events) != nil || events == nil {
			return nil, fmt.Errorf("invalid Windows hook events")
		}
	}
	for event, wanted := range newWindowsHookSettings(exe).Hooks {
		var groups []json.RawMessage
		if raw, ok := events[event]; ok && json.Unmarshal(raw, &groups) != nil {
			return nil, fmt.Errorf("invalid Windows hook groups")
		}
		next := []json.RawMessage{}
		found := make([]bool, len(wanted))
		for _, raw := range groups {
			var group map[string]json.RawMessage
			if json.Unmarshal(raw, &group) != nil || group == nil {
				next = append(next, raw)
				continue
			}
			var commands []json.RawMessage
			if json.Unmarshal(group["hooks"], &commands) != nil {
				next = append(next, raw)
				continue
			}
			kept := []json.RawMessage{}
			changed := false
			for _, command := range commands {
				// A hook argument is not always its event name, so match each wanted handler.
				i := slices.IndexFunc(wanted, func(group hookMatcherGroup) bool {
					legacy := group.Hooks[0]
					legacy.Command = "sh"
					legacy.Args = append([]string{"${CLAUDE_PLUGIN_ROOT}/bin/hook-wrapper.sh"}, legacy.Args...)
					return sameHookJSON(command, group.Hooks[0]) || !remove && sameHookJSON(command, legacy)
				})
				if i < 0 {
					kept = append(kept, command)
					continue
				}
				changed = true
				if !remove && !found[i] {
					encoded, _ := json.Marshal(wanted[i].Hooks[0])
					kept = append(kept, encoded)
					found[i] = true
				}
			}
			if !changed {
				next = append(next, raw)
				continue
			}
			// Do not discard foreign annotations on an emptied matcher group.
			if len(kept) == 0 && len(group) <= 2 {
				_, matcher := group["matcher"]
				if len(group) == 1 || matcher {
					continue
				}
			}
			group["hooks"], _ = json.Marshal(kept)
			encoded, _ := json.Marshal(group)
			next = append(next, encoded)
		}
		for i, group := range wanted {
			if !remove && !found[i] {
				encoded, _ := json.Marshal(group)
				next = append(next, encoded)
			}
		}
		if _, exists := events[event]; exists || len(next) > 0 {
			events[event], _ = json.Marshal(next)
		}
	}
	root["hooks"], _ = json.Marshal(events)
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return []installruntime.File{{Path: path, Before: before, Data: append(out, '\n'), Mode: 0600}}, nil
}

func sameHookJSON(data []byte, expected hookCommand) bool {
	var actual, want any
	if json.Unmarshal(data, &actual) != nil {
		return false
	}
	encoded, _ := json.Marshal(expected)
	_ = json.Unmarshal(encoded, &want)
	return reflect.DeepEqual(actual, want)
}
