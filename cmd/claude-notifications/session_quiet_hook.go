package main

import (
	"encoding/json"
	"io"
	"path/filepath"
	"strings"

	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

const (
	sessionQuietPre  = "SessionQuietPre"
	sessionQuietPost = "SessionQuietPost"

	maxQuietHookBytes = 1 << 20
)

// runSessionQuietHook serves the two Claude quiet hooks. It denies, confirms or
// says nothing, and never approves a tool call: any doubt leaves Claude's normal
// behaviour in place.
func runSessionQuietHook(event string, in io.Reader, out io.Writer, store *sessionquiet.Store) {
	defer func() { _ = recover() }() // a panic must reach neither stderr nor the exit code
	var input struct {
		SessionID string `json:"session_id"`
		CWD       string `json:"cwd"`
		ToolName  string `json:"tool_name"`
		ToolInput struct {
			Level    string `json:"level"`
			Category string `json:"category"`
		} `json:"tool_input"`
	}
	inputErr := json.NewDecoder(io.LimitReader(in, maxQuietHookBytes)).Decode(&input)
	var result map[string]string
	switch event {
	case sessionQuietPre:
		if inputErr != nil || !strings.HasSuffix(input.ToolName, "__notify") {
			return
		}
		level := store.Level("claude", input.SessionID)
		// Sound off cannot make an allowed call silent, so it is let through.
		if !sessionquiet.Decide(level, "mcp_"+input.ToolInput.Category).NoDesktop {
			return
		}
		result = map[string]string{"hookEventName": "PreToolUse", "permissionDecision": "deny",
			"permissionDecisionReason": "This chat session is set to " + level.Label() + " in Agent Chime. Do not retry; continue without notifying."}
	case sessionQuietPost:
		note := "Agent Chime could not change this session's level; tell the user it did not apply."
		level, levelErr := sessionquiet.ParseLevel(input.ToolInput.Level)
		if inputErr == nil && levelErr == nil {
			var info sessionquiet.Info
			if input.CWD != "" {
				info.Name = filepath.Base(input.CWD)
			}
			_ = store.Seen("claude", input.SessionID, info) // listing metadata only; must not block the change
			if store.SetLevel("claude", input.SessionID, level) == nil {
				note = "Agent Chime: this session is now " + level.Label() + "."
			}
		}
		result = map[string]string{"hookEventName": "PostToolUse", "additionalContext": note}
	default:
		return
	}
	_ = json.NewEncoder(out).Encode(map[string]any{"hookSpecificOutput": result})
}
