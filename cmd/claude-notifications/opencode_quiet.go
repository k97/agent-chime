package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/opencodeevent"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/777genius/agent-notifications/internal/strictjson"
)

// runOpenCodeQuiet serves the plugin's set_session_quiet tool once OpenCode has
// asked the user. The reply, not the exit code, carries the outcome.
func runOpenCodeQuiet(args []string, input io.ReadCloser, output io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return openCodeQuietOperation(ctx, args, input, output, ownedRuntimeDescriptor(), holdRuntimeLiveImage)
}

func openCodeQuietOperation(ctx context.Context, args []string, input io.ReadCloser, output io.Writer, owned runtimeProfileInput,
	hold func(context.Context, runtimeProfileInput) (*runtimeImageLease, error)) int {
	result := piQuietResult{Status: "rejected", Reason: setOpenCodeQuiet(ctx, args, input, owned, hold)}
	if result.Reason == "" {
		result.Status = "applied"
	}
	_ = json.NewEncoder(output).Encode(result)
	return 0
}

// setOpenCodeQuiet returns why nothing was changed, or "" once the level is stored.
func setOpenCodeQuiet(ctx context.Context, args []string, input io.ReadCloser, owned runtimeProfileInput,
	hold func(context.Context, runtimeProfileInput) (*runtimeImageLease, error)) string {
	if len(args) != 2 || args[0] != "--protocol" || args[1] != "1" {
		return "invalid_command"
	}
	raw, err := opencodeevent.ReadOwnedBounded(ctx, input)
	if err != nil || strictjson.Validate(raw, strictjson.Budget{Bytes: 4096, Depth: 8, Entries: 96}) != nil {
		return "invalid_frame"
	}
	var frame struct {
		Protocol                 int
		Origin, SessionID, Level string
	}
	if _, err := opencodeevent.ClosedObject(raw, []string{"protocol", "origin", "sessionID", "level"}, nil); err != nil ||
		json.Unmarshal(raw, &frame) != nil || frame.Protocol != 1 || strings.ContainsFunc(frame.SessionID, unicode.IsControl) {
		return "invalid_frame"
	}
	level, err := sessionquiet.ParseLevel(frame.Level)
	if err != nil {
		return "invalid_frame"
	}
	// The owner checks of opencode-event: our origin and control root, and the live host image.
	if !validPrivateOrigin(owned.Origin) || frame.Origin != owned.Origin || !canonicalPrivatePath(owned.ControlRoot) {
		return "not_registered"
	}
	held, err := hold(ctx, owned)
	if err != nil {
		return "not_registered"
	}
	defer held.Close()
	if sessionquiet.New(owned.ControlRoot).SetLevel(string(config.AgentOpenCode), frame.SessionID, level) != nil {
		return "store_unavailable"
	}
	return ""
}
