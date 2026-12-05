package geminisource

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"

	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

// QuietServer and QuietTool name the MCP entry setup writes. LegacyQuietServer
// is the pre-rename name that settings written by earlier setups still use.
const (
	QuietServer       = "agent-chime"
	LegacyQuietServer = "agent-notify"
	QuietTool         = "set_session_quiet"
)

// QuietServerArgs are the arguments setup gives the MCP server command.
var QuietServerArgs = []string{"mcp-server", "--integration", "gemini"}

// DecodeAfterTool returns the session, working folder and level of a successful
// set_session_quiet call on our server. Anything else is an error.
func DecodeAfterTool(ctx context.Context, payload []byte) (sessionID, cwd, level string, err error) {
	fail := errors.New("not_a_quiet_call")
	if ctx.Err() != nil || len(payload) == 0 || len(payload) > MaxPayloadBytes {
		return "", "", "", fail
	}
	var in struct {
		SessionID    string                 `json:"session_id"`
		CWD          string                 `json:"cwd"`
		Event        string                 `json:"hook_event_name"`
		ToolName     string                 `json:"tool_name"`
		ToolInput    struct{ Level string } `json:"tool_input"`
		ToolResponse *struct {
			Error json.RawMessage `json:"error"`
		} `json:"tool_response"`
		MCP *struct {
			Server string   `json:"server_name"`
			Tool   string   `json:"tool_name"`
			Args   []string `json:"args"`
		} `json:"mcp_context"`
	}
	d := json.NewDecoder(bytes.NewReader(payload))
	if d.Decode(&in) != nil || d.Decode(&struct{}{}) != io.EOF {
		return "", "", "", fail
	}
	// server_name is user chosen; the server's own arguments must match too.
	// Gemini v0.62.0 copies args from the settings entry (coreToolHookTriggers.ts extractMcpContext).
	// The installed binary can be newer than the settings, so the old name still counts.
	if in.Event != "AfterTool" || in.MCP == nil || (in.MCP.Server != QuietServer && in.MCP.Server != LegacyQuietServer) ||
		in.ToolName != "mcp_"+in.MCP.Server+"_"+QuietTool || in.MCP.Tool != QuietTool || !slices.Equal(in.MCP.Args, QuietServerArgs) ||
		in.ToolResponse == nil || (len(in.ToolResponse.Error) != 0 && string(in.ToolResponse.Error) != "null") || !validSession(in.SessionID) {
		return "", "", "", fail
	}
	l, err := sessionquiet.ParseLevel(in.ToolInput.Level)
	if err != nil {
		return "", "", "", fail
	}
	return in.SessionID, in.CWD, string(l), nil
}
