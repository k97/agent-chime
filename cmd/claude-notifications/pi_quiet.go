package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/777genius/agent-notifications/internal/agentnotify/piauthority"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/pievent"
	"github.com/777genius/agent-notifications/internal/pisource"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/777genius/plugin-kit-ai/install/integrationctl/agentplugins/adapters/nativeconfig"
)

// piQuietAuthority returns the session store of a verified installed binding.
type piQuietAuthority func(context.Context, string) (*sessionquiet.Store, error)

type piQuietResult struct {
	Status string `json:"status"` // "applied" | "rejected"
	Reason string `json:"reason,omitempty"`
}

// runPiQuiet serves the extension's set_session_quiet tool. The reply, not the
// exit code, carries the outcome.
func runPiQuiet(args []string, input io.ReadCloser, output io.Writer, authorize piQuietAuthority) (code int) {
	result := piQuietResult{Status: "rejected", Reason: "internal_error"}
	defer func() {
		if recover() != nil {
			result = piQuietResult{Status: "rejected", Reason: "internal_error"}
		}
		_ = json.NewEncoder(output).Encode(result)
	}()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, pievent.TotalBudget)
	defer cancel()
	result.Reason = setPiQuiet(ctx, args, input, authorize)
	if result.Reason == "" {
		result.Status = "applied"
	}
	return 0
}

// setPiQuiet returns why nothing was changed, or "" once the level is stored.
func setPiQuiet(ctx context.Context, args []string, input io.ReadCloser, authorize piQuietAuthority) string {
	selector, ok := parsePiEventArgs(args)
	if !ok {
		return "invalid_arguments"
	}
	payload, ok := readPiPayload(ctx, input)
	if !ok {
		return "invalid_arguments"
	}
	fields, ok := decodePiQuiet(payload)
	// A missing or mistyped member becomes "", which both checks below refuse.
	session, _ := fields["sessionId"].(string)
	name, _ := fields["level"].(string)
	level, levelErr := sessionquiet.ParseLevel(name)
	provider := string(config.AgentPi)
	_, keyErr := sessionquiet.Key(provider, session)
	if !ok || len(fields) != 3 || fields["piPid"] == nil || levelErr != nil || keyErr != nil || strings.ContainsFunc(session, unicode.IsControl) {
		return "invalid_arguments"
	}
	// As for pi-event, the claimed Pi PID must be the actual parent.
	if fields["piPid"] != float64(os.Getppid()) {
		return "caller_mismatch"
	}
	store, err := authorize(ctx, selector)
	if err != nil || ctx.Err() != nil {
		return "authority_denied"
	}
	if store.SetLevel(provider, session, level) != nil {
		return "store_unavailable"
	}
	return ""
}

// decodePiQuiet reads one flat JSON object. Unlike decoding into a struct, it
// refuses repeated keys and keeps key case significant.
func decodePiQuiet(data []byte) (map[string]any, bool) {
	if !utf8.Valid(data) { // the decoder would silently replace bad bytes
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	fields := map[string]any{}
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if _, repeated := fields[key]; err != nil || !ok || repeated {
			return nil, false
		}
		var value any
		if decoder.Decode(&value) != nil {
			return nil, false
		}
		fields[key] = value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, false
	}
	_, err := decoder.Token()
	return fields, err == io.EOF
}

// authorizePiQuiet applies the pi-event authority check. The quiet frame has no
// loaded revision, so the one Pi setup published is offered instead; Open denies
// it unless the installed receipts agree.
// shortcut: unlike pi-event, an extension loaded before an update is not refused;
// add loaded_revision to the frame if stale code must lose this tool.
func authorizePiQuiet(ctx context.Context, selector string) (*sessionquiet.Store, error) {
	filename := filepath.Join(filepath.Dir(selector), piauthority.RuntimeFile)
	info, err := os.Lstat(filename)
	if err != nil || !info.Mode().IsRegular() || info.Size() > pisource.MaxPayloadBytes {
		return nil, piauthority.ErrDenied
	}
	file, err := nativeconfig.New().ReadExactFile(filename)
	var published piauthority.Runtime
	if err != nil || json.Unmarshal(file.Body, &published) != nil {
		return nil, piauthority.ErrDenied
	}
	gate, _, _, _, err := piauthority.Open(ctx, selector, published.LoadedRevision)
	if err != nil {
		return nil, err
	}
	// The same root pi-event reads levels from.
	return sessionquiet.New(gate.Binding.ControlRoot), nil
}
