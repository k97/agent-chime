package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/stretchr/testify/require"
)

func quiet(t *testing.T) *sessionquiet.Store {
	return sessionquiet.New(filepath.Join(t.TempDir(), "agent-notifications"))
}

func hook(event, body string, s *sessionquiet.Store) string {
	var out bytes.Buffer
	runSessionQuietHook(event, strings.NewReader(body), &out, s)
	return out.String()
}

const setTool, notifyTool = "mcp__agent-notifications__set_session_quiet", "mcp__agent-notifications__notify"

const couldNotChange = `{"hookSpecificOutput":{"additionalContext":"Agent Chime could not change this session's level; tell the user it did not apply.","hookEventName":"PostToolUse"}}`

func TestPostHookConfirms(t *testing.T) {
	s := quiet(t)
	out := hook("SessionQuietPost", `{"session_id":"S","cwd":"/w/api-server","tool_name":"`+setTool+`","tool_input":{"level":"quiet"}}`, s)
	require.Equal(t, sessionquiet.Quiet, s.Level("claude", "S"))
	require.JSONEq(t, `{"hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":"Agent Chime: this session is now Quiet."}}`, out)
	list, err := s.List(1)
	require.NoError(t, err)
	require.Equal(t, "api-server", list[0].Name)
}

func TestPostHookWithoutSession(t *testing.T) {
	s := quiet(t)
	body := `{"tool_name":"` + setTool + `","tool_input":{"level":"mute_all"}}`
	require.JSONEq(t, couldNotChange, hook("SessionQuietPost", body, s))
	require.JSONEq(t, couldNotChange, hook("SessionQuietPost", body, nil))
	list, err := s.List(1)
	require.NoError(t, err)
	require.Empty(t, list)
}

func TestPostHookRefusesBadInput(t *testing.T) {
	for _, body := range []string{
		`not json`,
		`{"session_id":"S"}`,
		`{"session_id":"S","tool_input":{"level":"loud"}}`,
		`{"session_id":"unknown","tool_input":{"level":"mute_all"}}`,
		`{"session_id":7,"tool_input":{"level":"mute_all"}}`,
	} {
		s := quiet(t)
		require.JSONEq(t, couldNotChange, hook("SessionQuietPost", body, s), body)
		list, err := s.List(1)
		require.NoError(t, err)
		require.Empty(t, list, body)
	}
}

// A damaged seen record fails Seen; the level the user asked for must still apply.
func TestPostHookAppliesDespiteSeenError(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agent-notifications")
	s := sessionquiet.New(root)
	require.NoError(t, s.Seen("claude", "S", sessionquiet.Info{}))
	key, err := sessionquiet.Key("claude", "S")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "sessions", key+".seen.json"), []byte("{"), 0o600))
	require.Error(t, s.Seen("claude", "S", sessionquiet.Info{}))
	out := hook("SessionQuietPost", `{"session_id":"S","tool_input":{"level":"mute_all"}}`, s)
	require.Contains(t, out, "now Mute all")
	require.Equal(t, sessionquiet.MuteAll, s.Level("claude", "S"))
}

func TestPreHookDecisions(t *testing.T) {
	for _, c := range []struct {
		level    sessionquiet.Level
		tool     string
		category string
		deny     bool
	}{
		{sessionquiet.Quiet, notifyTool, "info", true},
		{sessionquiet.Quiet, notifyTool, "progress", true},
		{sessionquiet.Quiet, notifyTool, "attention", false},
		{sessionquiet.MuteAll, notifyTool, "attention", true},
		{sessionquiet.SoundOff, notifyTool, "info", false},
		{sessionquiet.Notify, notifyTool, "info", false},
		{sessionquiet.MuteAll, setTool, "", false}, // never blocks unmute
	} {
		s := quiet(t)
		require.NoError(t, s.SetLevel("claude", "S", c.level))
		out := hook("SessionQuietPre", `{"session_id":"S","tool_name":"`+c.tool+`","tool_input":{"category":"`+c.category+`"}}`, s)
		if !c.deny {
			require.Empty(t, out, "%v", c)
			continue
		}
		require.JSONEq(t, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"This chat session is set to `+
			c.level.Label()+` in Agent Chime. Do not retry; continue without notifying."}}`, out, "%v", c)
	}
	require.Empty(t, hook("SessionQuietPre", `not json`, quiet(t)))
	require.Empty(t, hook("SessionQuietPre", `{"session_id":"S","tool_name":"`+notifyTool+`","tool_input":{"category":"info"}}`, nil))
	muted := quiet(t)
	require.NoError(t, muted.SetLevel("claude", "S", sessionquiet.MuteAll))
	require.Empty(t, hook("SessionQuietPre", `{"session_id":"S","tool_name":"`+notifyTool+`","tool_input":"bad"}`, muted))
	require.Empty(t, hook("SessionQuietPre", `{"session_id":"other","tool_name":"`+notifyTool+`","tool_input":{"category":"info"}}`, muted))
}

// Both claude routes reach the quiet hook without building a handler or logger.
func TestPostHookRoutedBeforeHandler(t *testing.T) {
	for _, extra := range [][]string{nil, {"--product", "claude"}} {
		home, pluginRoot := t.TempDir(), t.TempDir()
		for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
			t.Setenv(name, home)
		}
		t.Setenv("CLAUDE_PLUGIN_ROOT", pluginRoot)
		control, err := installruntime.ControlRoot()
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(control, home), control)
		require.NoError(t, os.MkdirAll(filepath.Dir(control), 0o700))

		inRead, inWrite, err := os.Pipe()
		require.NoError(t, err)
		outRead, outWrite, err := os.Pipe()
		require.NoError(t, err)
		_, err = inWrite.WriteString(`{"session_id":"S","tool_input":{"level":"quiet"}}`)
		require.NoError(t, err)
		require.NoError(t, inWrite.Close())
		stdin, stdout := os.Stdin, os.Stdout
		os.Stdin, os.Stdout = inRead, outWrite
		func() {
			defer func() { os.Stdin, os.Stdout = stdin, stdout }()
			runHandleHook(append([]string{"SessionQuietPost"}, extra...))
		}()
		require.NoError(t, outWrite.Close())
		out, err := io.ReadAll(outRead)
		require.NoError(t, err)
		require.NoError(t, inRead.Close())
		require.NoError(t, outRead.Close())

		require.Contains(t, string(out), "now Quiet")
		require.Equal(t, sessionquiet.Quiet, sessionquiet.New(control).Level("claude", "S"))
		entries, err := os.ReadDir(pluginRoot)
		require.NoError(t, err)
		require.Empty(t, entries, "the quiet route must not start the hook handler")
	}
}

func shippedHooks(t *testing.T) hookSettings {
	t.Helper()
	data, err := os.ReadFile("../../hooks/hooks.json")
	require.NoError(t, err)
	var settings hookSettings
	require.NoError(t, json.Unmarshal(data, &settings))
	return settings
}

func TestQuietMatchers(t *testing.T) {
	shipped := shippedHooks(t).Hooks
	for suffix, event := range map[string]string{"notify": "PreToolUse", "set_session_quiet": "PostToolUse"} {
		groups := shipped[event]
		require.NotEmpty(t, groups, event)
		re := regexp.MustCompile(groups[len(groups)-1].Matcher)
		for _, server := range []string{"agent-chime", "agent_chime", "plugin_agent-notify_agent-chime", "agent-notifications", "agent_notifications", "plugin_agent-notify_agent-notifications"} {
			require.True(t, re.MatchString("mcp__"+server+"__"+suffix), server)
		}
		require.False(t, re.MatchString("mcp__other__"+suffix))
		require.False(t, re.MatchString("mcp__agent-notifications__notification_status"))
	}
}

func TestQuietMatchersWindowsParity(t *testing.T) {
	shape := func(settings hookSettings) map[string][]string {
		out := map[string][]string{}
		for event, groups := range settings.Hooks {
			for _, group := range groups {
				for _, command := range group.Hooks {
					out[event] = append(out[event], group.Matcher+" -> "+command.Args[len(command.Args)-1])
				}
			}
		}
		return out
	}
	require.Equal(t, shape(shippedHooks(t)), shape(newWindowsHookSettings(`C:\Tools\claude-notifications-windows-amd64.exe`)))
}

// The quiet hooks' arguments differ from their event names; Windows install,
// refresh and removal must still own them.
func TestQuietWindowsInstallRefreshRemove(t *testing.T) {
	const exe = `C:\T\claude-notifications-windows-amd64.exe`
	foreign := hookCommand{Type: "command", Command: "foreign", Timeout: 5}
	withForeign := func(settings hookSettings) hookSettings {
		group := &settings.Hooks["PreToolUse"][1]
		group.Hooks = append(group.Hooks, foreign)
		return settings
	}
	older := newWindowsHookSettings(exe) // exec form written before the quiet hooks existed
	delete(older.Hooks, "PostToolUse")
	older.Hooks["PreToolUse"] = older.Hooks["PreToolUse"][:1]
	for name, c := range map[string]struct {
		start, installed hookSettings
		kept             []hookCommand
	}{
		"shipped":              {start: shippedHooks(t), installed: newWindowsHookSettings(exe)},
		"upgrade":              {start: older, installed: newWindowsHookSettings(exe)},
		"foreign beside quiet": {start: withForeign(shippedHooks(t)), installed: withForeign(newWindowsHookSettings(exe)), kept: []hookCommand{foreign}},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "hooks.json")
			data, err := json.Marshal(c.start)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, data, 0o600))
			apply := func(remove bool) hookSettings {
				files, err := prepareRuntimeHooks(path, exe, remove)
				require.NoError(t, err)
				require.Len(t, files, 1)
				require.NoError(t, os.WriteFile(path, files[0].Data, 0o600))
				var settings hookSettings
				require.NoError(t, json.Unmarshal(files[0].Data, &settings))
				return settings
			}
			require.Equal(t, c.installed, apply(false), "install")
			require.Equal(t, c.installed, apply(false), "refresh")
			var left []hookCommand
			for _, groups := range apply(true).Hooks {
				for _, group := range groups {
					left = append(left, group.Hooks...)
				}
			}
			require.Equal(t, c.kept, left, "remove")
		})
	}
}

// Hooks and the MCP registration update separately, so the shipped and
// Windows matchers accept the old and the new server name, and nothing else.
func TestQuietMatchersAcceptOldAndNewServerNames(t *testing.T) {
	for name, settings := range map[string]hookSettings{"shipped": shippedHooks(t), "windows": newWindowsHookSettings(`C:\T\claude-notifications.exe`)} {
		for suffix, event := range map[string]string{"notify": "PreToolUse", "set_session_quiet": "PostToolUse"} {
			groups := settings.Hooks[event]
			re := regexp.MustCompile(groups[len(groups)-1].Matcher)
			for _, server := range []string{"agent-chime", "agent_chime", "plugin_agent-notify_agent-chime", "agent-notifications", "agent_notifications", "plugin_agent-notify_agent-notifications"} {
				require.True(t, re.MatchString("mcp__"+server+"__"+suffix), name+" "+server)
			}
			for _, tool := range []string{"mcp__agent-chime__notification_status", "mcp__agent-chimes__" + suffix, "mcp__other__" + suffix, "mcp__agent-chime__" + suffix + "_x"} {
				require.False(t, re.MatchString(tool), name+" "+tool)
			}
		}
	}
}
