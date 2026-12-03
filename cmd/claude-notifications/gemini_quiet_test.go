package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/stretchr/testify/require"
)

const geminiQuietCall = `{"session_id":"S","hook_event_name":"AfterTool","cwd":"/w","tool_name":"mcp_agent-notify_set_session_quiet",` +
	`"tool_input":{"level":"quiet"},"tool_response":{"llmContent":"Requested.","returnDisplay":"Requested."},` +
	`"mcp_context":{"server_name":"agent-notify","tool_name":"set_session_quiet","command":"/r/bin","args":["mcp-server","--integration","gemini"]}}`

func geminiQuietHook(t *testing.T, root, body string) string {
	t.Helper()
	var out bytes.Buffer
	code := runGeminiEvent([]string{"--control-root", root, "--binding", "b", "--event", "AfterTool"}, io.NopCloser(strings.NewReader(body)), &out)
	require.Equal(t, 0, code)
	return out.String()
}

func TestGeminiQuietHookApplies(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agent-notifications")
	out := geminiQuietHook(t, root, geminiQuietCall)
	require.JSONEq(t, `{"hookSpecificOutput":{"hookEventName":"AfterTool","additionalContext":"Agent Chime: this session is now Quiet."}}`, out)
	require.Equal(t, sessionquiet.Quiet, sessionquiet.New(root).Level("gemini", "S"))
	require.Equal(t, sessionquiet.Notify, sessionquiet.New(root).Level("claude", "S"))
}

// As with the Claude hook, a session set from chat is listed by its folder.
func TestGeminiQuietHookListsTheFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agent-notifications")
	geminiQuietHook(t, root, geminiQuietCall)
	list, err := sessionquiet.New(root).List(sessionquiet.ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "w", list[0].Name)
	other := filepath.Join(t.TempDir(), "agent-notifications")
	geminiQuietHook(t, other, strings.Replace(geminiQuietCall, `"cwd":"/w",`, ``, 1))
	list, err = sessionquiet.New(other).List(sessionquiet.ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Empty(t, list[0].Name)
}

func TestGeminiQuietHookWritesNothingElse(t *testing.T) {
	const couldNot = `{"hookSpecificOutput":{"hookEventName":"AfterTool","additionalContext":"Agent Chime could not change this session's level; tell the user it did not apply."}}`
	for name, body := range map[string]string{
		"wrong server": strings.Replace(geminiQuietCall, `"server_name":"agent-notify"`, `"server_name":"other"`, 1),
		"failed tool":  strings.Replace(geminiQuietCall, `"returnDisplay":"Requested."`, `"returnDisplay":"x","error":{"message":"m"}`, 1),
		"no session":   strings.Replace(geminiQuietCall, `"session_id":"S",`, ``, 1),
		"not json":     `{`,
	} {
		root := filepath.Join(t.TempDir(), "agent-notifications")
		require.JSONEq(t, couldNot, geminiQuietHook(t, root, body), name)
		list, err := sessionquiet.New(root).List(1)
		require.NoError(t, err, name)
		require.Empty(t, list, name)
	}
}
