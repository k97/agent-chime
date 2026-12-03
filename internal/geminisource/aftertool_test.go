package geminisource

import (
	"context"
	"strings"
	"testing"
)

const quietCall = `{"session_id":"S","hook_event_name":"AfterTool","cwd":"/w","tool_name":"mcp_agent-notify_set_session_quiet",` +
	`"tool_input":{"level":"quiet"},"tool_response":{"llmContent":"Requested.","returnDisplay":"Requested."},` +
	`"mcp_context":{"server_name":"agent-notify","tool_name":"set_session_quiet","command":"/r/bin","args":["mcp-server","--integration","gemini"]}}`

func TestDecodeAfterTool(t *testing.T) {
	session, cwd, level, err := DecodeAfterTool(context.Background(), []byte(quietCall))
	if err != nil || session != "S" || cwd != "/w" || level != "quiet" {
		t.Fatalf("got %q %q %q %v", session, cwd, level, err)
	}
	// A null error is how JSON carries an absent one.
	nullError := strings.Replace(quietCall, `"returnDisplay":"Requested."`, `"returnDisplay":"Requested.","error":null`, 1)
	if _, _, _, err := DecodeAfterTool(context.Background(), []byte(nullError)); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeAfterToolRefuses(t *testing.T) {
	for name, payload := range map[string]string{
		"wrong tool":       strings.Replace(quietCall, `"tool_name":"mcp_agent-notify_set_session_quiet"`, `"tool_name":"mcp_agent-notify_notify"`, 1),
		"wrong mcp tool":   strings.Replace(quietCall, `"tool_name":"set_session_quiet"`, `"tool_name":"notify"`, 1),
		"wrong server":     strings.Replace(quietCall, `"server_name":"agent-notify"`, `"server_name":"other"`, 1),
		"no mcp context":   strings.Replace(quietCall, `,"mcp_context":{"server_name":"agent-notify","tool_name":"set_session_quiet","command":"/r/bin","args":["mcp-server","--integration","gemini"]}`, ``, 1),
		"foreign args":     strings.Replace(quietCall, `"--integration","gemini"`, `"--integration","claude"`, 1),
		"failed tool":      strings.Replace(quietCall, `"returnDisplay":"Requested."`, `"returnDisplay":"x","error":{"type":"mcp_tool_error","message":"m"}`, 1),
		"no tool response": strings.Replace(quietCall, `"tool_response":{"llmContent":"Requested.","returnDisplay":"Requested."},`, ``, 1),
		"missing session":  strings.Replace(quietCall, `"session_id":"S",`, ``, 1),
		"empty session":    strings.Replace(quietCall, `"session_id":"S"`, `"session_id":""`, 1),
		"control session":  strings.Replace(quietCall, `"session_id":"S"`, `"session_id":"a\nb"`, 1),
		"wrong event":      strings.Replace(quietCall, `"AfterTool"`, `"BeforeTool"`, 1),
		"bad level":        strings.Replace(quietCall, `"level":"quiet"`, `"level":"loud"`, 1),
		"trailing data":    quietCall + `{}`,
		"not json":         `not json`,
		"oversized":        strings.Replace(quietCall, `"cwd":"/w"`, `"cwd":"`+strings.Repeat("x", MaxPayloadBytes)+`"`, 1),
		"empty":            ``,
		"session not text": strings.Replace(quietCall, `"session_id":"S"`, `"session_id":7`, 1),
	} {
		session, cwd, level, err := DecodeAfterTool(context.Background(), []byte(payload))
		if err == nil || session != "" || cwd != "" || level != "" {
			t.Errorf("%s: accepted %q %q %q", name, session, cwd, level)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := DecodeAfterTool(ctx, []byte(quietCall)); err == nil {
		t.Error("cancelled context accepted")
	}
}
