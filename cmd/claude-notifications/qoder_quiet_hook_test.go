package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/qodersource"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/stretchr/testify/require"
)

const qoderQuietCall = `{"session_id":"S","hook_event_name":"PostToolUse","cwd":"/w","tool_name":"mcp__agent-chime__set_session_quiet",` +
	`"tool_input":{"level":"quiet"},"tool_response":{"status":"requested"},"tool_use_id":"t1",` +
	`"mcp_context":{"server_name":"agent-chime","tool_name":"set_session_quiet"},"original_request_name":"set_session_quiet"}`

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

// qoderAlertStore points the default control root, which Qoder alerts read
// through sessionquiet.Open, at a fresh temporary home and returns that store.
func qoderAlertStore(t *testing.T) *sessionquiet.Store {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xc"))
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	root, err := installruntime.ControlRoot()
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(root, home), root)
	store := sessionquiet.Open()
	require.NotNil(t, store)
	return store
}

func requireNoQoderLevels(t *testing.T, store *sessionquiet.Store, name string) {
	t.Helper()
	list, err := store.List(1)
	require.NoError(t, err, name)
	require.Empty(t, list, name)
}

// The level lands where Qoder alerts read it, even when the managed
// --control-root differs from the default root.
func TestQoderQuietHookApplies(t *testing.T) {
	released := admitQoderQuiet(t, true)
	alerts := qoderAlertStore(t)
	control := filepath.Join(t.TempDir(), "custom-control")
	defaultRoot, err := installruntime.ControlRoot()
	require.NoError(t, err)
	require.NotEqual(t, defaultRoot, control)
	out := qoderQuiet(t, control, qoderQuietCall)
	require.JSONEq(t, `{"hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":"Agent Chime: this session is now Quiet."}}`, out)
	require.Equal(t, sessionquiet.Quiet, alerts.Level("qoder", "S"))
	require.Equal(t, sessionquiet.Notify, alerts.Level("claude", "S"))
	_, err = os.Stat(filepath.Join(control, "sessions"))
	require.True(t, os.IsNotExist(err), "level written under --control-root")
	require.Equal(t, 1, *released)
}

func TestQoderQuietHookWritesNothingElse(t *testing.T) {
	admitQoderQuiet(t, true)
	alerts := qoderAlertStore(t)
	for name, body := range map[string]string{
		"foreign server":  strings.Replace(qoderQuietCall, `"server_name":"agent-chime"`, `"server_name":"other"`, 1),
		"foreign tool":    strings.Replace(qoderQuietCall, `"tool_name":"set_session_quiet"}`, `"tool_name":"notify"}`, 1),
		"no mcp context":  strings.Replace(qoderQuietCall, `,"mcp_context":{"server_name":"agent-chime","tool_name":"set_session_quiet"}`, ``, 1),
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
		requireNoQoderLevels(t, alerts, name)
	}
}

func TestQoderQuietHookNeedsReceiptAndLease(t *testing.T) {
	admitQoderQuiet(t, false)
	alerts := qoderAlertStore(t)
	root := filepath.Join(t.TempDir(), "agent-notifications")
	require.JSONEq(t, qoderCouldNot, qoderQuiet(t, root, qoderQuietCall))
	requireNoQoderLevels(t, alerts, "refused binding")

	// The real check: no installation under this root, so nothing is created.
	qoderQuietAdmit = managedQoderQuietLease
	for _, root := range []string{filepath.Join(t.TempDir(), "absent"), t.TempDir()} {
		require.JSONEq(t, qoderCouldNot, qoderQuiet(t, root, qoderQuietCall))
		_, err := os.Stat(filepath.Join(root, "sessions"))
		require.True(t, os.IsNotExist(err), root)
	}
	requireNoQoderLevels(t, alerts, "real check")
	var out bytes.Buffer
	runQoderQuietHook([]string{"--control-root", "relative", "--binding", "B"}, strings.NewReader(qoderQuietCall), &out)
	require.JSONEq(t, qoderCouldNot, out.String())
}

// Packages built before the rename name the old server and keep calling the
// shared engine, which may already be newer.
func TestQoderQuietHookAcceptsOldServerName(t *testing.T) {
	admitQoderQuiet(t, true)
	alerts := qoderAlertStore(t)
	root := filepath.Join(t.TempDir(), "control")
	require.JSONEq(t, qoderCouldNot, qoderQuiet(t, root, strings.ReplaceAll(qoderQuietCall, "agent-chime", "agent-notifications")))
	requireNoQoderLevels(t, alerts, "not a quiet server name")
	out := qoderQuiet(t, root, strings.ReplaceAll(qoderQuietCall, "agent-chime", "agent-notify"))
	require.JSONEq(t, `{"hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":"Agent Chime: this session is now Quiet."}}`, out)
	require.Equal(t, sessionquiet.Quiet, alerts.Level("qoder", "S"))
}
