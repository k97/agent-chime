package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"path/filepath"
	"time"

	"github.com/777genius/agent-notifications/internal/qoderpackage"
	"github.com/777genius/agent-notifications/internal/qodersource"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

// qoderQuietAdmit holds the managed Qoder lease when the receipt admits this
// binding; tests replace it.
var qoderQuietAdmit = managedQoderQuietLease

func managedQoderQuietLease(ctx context.Context, control, binding string) (func(), bool) {
	_, release, _, _, ok := managedQoderLease(ctx, control, binding)
	return release, ok
}

// runQoderQuietHook serves the PostToolUse hook on our set_session_quiet tool.
// It writes the level only for our server's call under a valid managed
// receipt (checked against --control-root), and always ends with one JSON line
// so a failure never blocks Qoder.
func runQoderQuietHook(args []string, in io.Reader, out io.Writer) {
	note := "Agent Chime could not change this session's level; tell the user it did not apply."
	defer func() {
		_ = recover()
		_ = json.NewEncoder(out).Encode(map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": "PostToolUse", "additionalContext": note}})
	}()
	f := flag.NewFlagSet("qoder-quiet-hook", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	var control, binding string
	f.StringVar(&control, "control-root", "", "")
	f.StringVar(&binding, "binding", "", "")
	if f.Parse(args) != nil || f.NArg() != 0 || !filepath.IsAbs(control) || binding == "" {
		return
	}
	// Buffer bounded input before taking the lease, as the alert hook does.
	raw, err := io.ReadAll(io.LimitReader(in, qodersource.MaxPayloadBytes+1))
	if err != nil || len(raw) > qodersource.MaxPayloadBytes {
		return
	}
	var call struct {
		SessionID string                 `json:"session_id"`
		Event     string                 `json:"hook_event_name"`
		ToolInput struct{ Level string } `json:"tool_input"`
		MCP       *struct {
			Server string `json:"server_name"`
			Tool   string `json:"tool_name"`
		} `json:"mcp_context"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if d.Decode(&call) != nil || d.Decode(&struct{}{}) != io.EOF || call.Event != "PostToolUse" ||
		call.MCP == nil || (call.MCP.Server != qoderpackage.QuietServer && call.MCP.Server != qoderpackage.LegacyQuietServer) || call.MCP.Tool != qoderpackage.QuietTool {
		return
	}
	level, err := sessionquiet.ParseLevel(call.ToolInput.Level)
	if err != nil {
		return
	}
	// Well under the hook's 40 second timeout, so the note is always written.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	release, ok := qoderQuietAdmit(ctx, control, binding)
	if !ok {
		return
	}
	defer release()
	// Write where Qoder alerts (internal/hooks) and the Sessions page read it,
	// the default store, not under --control-root.
	if sessionquiet.Open().SetLevel("qoder", call.SessionID, level) == nil {
		note = "Agent Chime: this session is now " + level.Label() + "."
	}
}
