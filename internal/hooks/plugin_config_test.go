package hooks

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

type pluginHookSettings struct {
	Hooks map[string][]pluginHookMatcherGroup `json:"hooks"`
}

type pluginHookMatcherGroup struct {
	Matcher string              `json:"matcher,omitempty"`
	Hooks   []pluginHookCommand `json:"hooks"`
}

type pluginHookCommand struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Timeout int      `json:"timeout"`
	Shell   string   `json:"shell,omitempty"`
}

func TestPluginHooksUseExecFormWrapper(t *testing.T) {
	data, err := os.ReadFile("../../hooks/hooks.json")
	if err != nil {
		t.Fatal(err)
	}

	raw := string(data)
	for _, forbidden := range []string{
		"hook-wrapper.sh handle-hook",
		"$input",
		"powershell",
		`"shell"`,
	} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("default hooks config contains %q", forbidden)
		}
	}

	var settings pluginHookSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}

	type group struct{ matcher, arg string }
	expected := map[string][]group{
		"PreToolUse": {
			{"ExitPlanMode|AskUserQuestion", "PreToolUse"},
			{"^mcp__.*agent[-_](chime|notifications)__notify$", "SessionQuietPre"},
		},
		"PostToolUse":      {{"^mcp__.*agent[-_](chime|notifications)__set_session_quiet$", "SessionQuietPost"}},
		"Notification":     {{"permission_prompt", "Notification"}},
		"Stop":             {{"", "Stop"}},
		"SubagentStop":     {{"", "SubagentStop"}},
		"TeammateIdle":     {{"", "TeammateIdle"}},
		"UserPromptSubmit": {{"", "UserPromptSubmit"}},
	}
	if len(settings.Hooks) != len(expected) {
		t.Fatalf("hook events = %d, want %d", len(settings.Hooks), len(expected))
	}

	for hookEvent, want := range expected {
		groups := settings.Hooks[hookEvent]
		if len(groups) != len(want) {
			t.Fatalf("%s groups = %d, want %d", hookEvent, len(groups), len(want))
		}
		for i, expectedGroup := range want {
			if groups[i].Matcher != expectedGroup.matcher {
				t.Fatalf("%s matcher = %q, want %q", hookEvent, groups[i].Matcher, expectedGroup.matcher)
			}
			if len(groups[i].Hooks) != 1 {
				t.Fatalf("%s commands = %d, want 1", hookEvent, len(groups[i].Hooks))
			}

			hook := groups[i].Hooks[0]
			if hook.Type != "command" {
				t.Fatalf("%s type = %q, want command", hookEvent, hook.Type)
			}
			if hook.Command != "sh" {
				t.Fatalf("%s command = %q, want sh", hookEvent, hook.Command)
			}
			wantArgs := []string{"${CLAUDE_PLUGIN_ROOT}/bin/hook-wrapper.sh", "handle-hook", expectedGroup.arg}
			if !reflect.DeepEqual(hook.Args, wantArgs) {
				t.Fatalf("%s args = %#v, want %#v", hookEvent, hook.Args, wantArgs)
			}
			if hook.Shell != "" {
				t.Fatalf("%s shell = %q, want empty", hookEvent, hook.Shell)
			}
			if hook.Timeout != 30 {
				t.Fatalf("%s timeout = %d, want 30", hookEvent, hook.Timeout)
			}
		}
	}
}
