package main

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"time"

	"github.com/777genius/agent-notifications/internal/geminisource"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

// runGeminiQuiet serves the AfterTool hook on our set_session_quiet tool. It
// only confirms or reports failure to the model, and always exits 0 with one
// JSON line, so a failure here never blocks Gemini.
func runGeminiQuiet(a geminiEventArgs, input io.ReadCloser, output io.Writer) int {
	note := "Agent Chime could not change this session's level; tell the user it did not apply."
	defer func() {
		_ = recover()
		_ = json.NewEncoder(output).Encode(map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": "AfterTool", "additionalContext": note}})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	payload, ok := readGeminiPayload(ctx, input)
	if !ok {
		return 0
	}
	session, cwd, decoded, err := geminisource.DecodeAfterTool(ctx, payload)
	if err != nil {
		return 0
	}
	store, level := sessionquiet.New(a.ControlRoot), sessionquiet.Level(decoded)
	var info sessionquiet.Info
	if cwd != "" {
		info.Name = filepath.Base(cwd)
	}
	_ = store.Seen("gemini", session, info) // listing metadata only; must not block the change
	if store.SetLevel("gemini", session, level) == nil {
		note = "Agent Chime: this session is now " + level.Label() + "."
	}
	return 0
}
