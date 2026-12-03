package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/qodersource"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/stretchr/testify/require"
)

const qoderQuietCall = `{"session_id":"S","hook_event_name":"PostToolUse","cwd":"/w","tool_name":"mcp__agent-notify__set_session_quiet",` +
	`"tool_input":{"level":"quiet"},"tool_response":{"status":"requested"},"tool_use_id":"t1",` +
	`"mcp_context":{"server_name":"agent-notify","tool_name":"set_session_quiet"},"original_request_name":"set_session_quiet"}`

const qoderCouldNot = `{"hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":"Agent Chime could not change this session's level; tell the user it did not apply."}}`

func qoderQuiet(t *testing.T, root, body string) string {
	t.Helper()
	var out bytes.Buffer
	runQoderQuietHook([]string{"--control-root", root, "--binding", "B"}, strings.NewReader(body), &out)
	return out.String()
}

// admitQoderQuiet stands in for the managed receipt and lease check.
func admitQoderQuiet(t *testing.T, admit bool) *int {
	t.Helper()
	released := new(int)
	old := qoderQuietAdmit
	t.Cleanup(func() { qoderQuietAdmit = old })
	qoderQuietAdmit = func(_ context.Context, control, binding string) (func(), bool) {
		if !admit || binding != "B" || !filepath.IsAbs(control) {
			return nil, false
		}
		return func() { *released++ }, true
	}
	return released
}

func requireNoQoderLevels(t *testing.T, root, name string) {
	t.Helper()
	list, err := sessionquiet.New(root).List(1)
	require.NoError(t, err, name)
	require.Empty(t, list, name)
}

func TestQoderQuietHookApplies(t *testing.T) {
	released := admitQoderQuiet(t, true)
	root := filepath.Join(t.TempDir(), "agent-notifications")
	out := qoderQuiet(t, root, qoderQuietCall)
	require.JSONEq(t, `{"hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":"Agent Chime: this session is now Quiet."}}`, out)
	require.Equal(t, sessionquiet.Quiet, sessionquiet.New(root).Level("qoder", "S"))
	require.Equal(t, sessionquiet.Notify, sessionquiet.New(root).Level("claude", "S"))
	require.Equal(t, 1, *released)
}

func TestQoderQuietHookWritesNothingElse(t *testing.T) {
	admitQoderQuiet(t, true)
	for name, body := range map[string]string{
		"foreign server":  strings.Replace(qoderQuietCall, `"server_name":"agent-notify"`, `"server_name":"other"`, 1),
		"foreign tool":    strings.Replace(qoderQuietCall, `"tool_name":"set_session_quiet"}`, `"tool_name":"notify"}`, 1),
		"no mcp context":  strings.Replace(qoderQuietCall, `,"mcp_context":{"server_name":"agent-notify","tool_name":"set_session_quiet"}`, ``, 1),
		"other event":     strings.Replace(qoderQuietCall, `"PostToolUse"`, `"PreToolUse"`, 1),
		"no session":      strings.Replace(qoderQuietCall, `"session_id":"S",`, ``, 1),
		"unknown session": strings.Replace(qoderQuietCall, `"session_id":"S"`, `"session_id":"unknown"`, 1),
		"bad level":       strings.Replace(qoderQuietCall, `"level":"quiet"`, `"level":"loud"`, 1),
		"trailing value":  qoderQuietCall + `{}`,
		"not json":        `{`,
		"oversized":       strings.Replace(qoderQuietCall, `"cwd":"/w"`, `"cwd":"`+strings.Repeat("x", qodersource.MaxPayloadBytes)+`"`, 1),
	} {
		root := filepath.Join(t.TempDir(), "agent-notifications")
		require.JSONEq(t, qoderCouldNot, qoderQuiet(t, root, body), name)
		requireNoQoderLevels(t, root, name)
	}
}

func TestQoderQuietHookNeedsReceiptAndLease(t *testing.T) {
	admitQoderQuiet(t, false)
	root := filepath.Join(t.TempDir(), "agent-notifications")
	require.JSONEq(t, qoderCouldNot, qoderQuiet(t, root, qoderQuietCall))
	requireNoQoderLevels(t, root, "refused binding")

	// The real check: no installation under this root, so nothing is created.
	qoderQuietAdmit = managedQoderQuietLease
	for _, root := range []string{filepath.Join(t.TempDir(), "absent"), t.TempDir()} {
		require.JSONEq(t, qoderCouldNot, qoderQuiet(t, root, qoderQuietCall))
		_, err := os.Stat(filepath.Join(root, "sessions"))
		require.True(t, os.IsNotExist(err), root)
	}
	var out bytes.Buffer
	runQoderQuietHook([]string{"--control-root", "relative", "--binding", "B"}, strings.NewReader(qoderQuietCall), &out)
	require.JSONEq(t, qoderCouldNot, out.String())
}
