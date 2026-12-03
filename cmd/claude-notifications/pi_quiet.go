package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/777genius/agent-notifications/internal/agentnotify/piauthority"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/pievent"
	"github.com/777genius/agent-notifications/internal/pisource"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

// piQuietAuthority returns the session store of a verified installed binding.
type piQuietAuthority func(context.Context, string, pisource.Revision) (*sessionquiet.Store, error)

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
	fields, ok := decodePiObject(payload)
	// A missing or mistyped member stays "", which both checks below refuse.
	var session, name string
	_ = json.Unmarshal(fields["sessionId"], &session)
	_ = json.Unmarshal(fields["level"], &name)
	level, levelErr := sessionquiet.ParseLevel(name)
	provider := string(config.AgentPi)
	_, keyErr := sessionquiet.Key(provider, session)
	revision, isRevision := decodePiRevision(fields["loaded_revision"])
	if !ok || len(fields) != 4 || fields["piPid"] == nil || levelErr != nil || keyErr != nil || !isRevision || strings.ContainsFunc(session, unicode.IsControl) {
		return "invalid_arguments"
	}
	// As for pi-event, the claimed Pi PID must be the actual parent.
	if string(fields["piPid"]) != strconv.Itoa(os.Getppid()) {
		return "caller_mismatch"
	}
	store, err := authorize(ctx, selector, revision)
	if err != nil || ctx.Err() != nil {
		return "authority_denied"
	}
	if store.SetLevel(provider, session, level) != nil {
		return "store_unavailable"
	}
	return ""
}

// decodePiObject splits one JSON object into its members. Unlike decoding into
// a struct, it refuses repeated keys and keeps key case significant.
func decodePiObject(data []byte) (map[string]json.RawMessage, bool) {
	if !utf8.Valid(data) { // the decoder would silently replace bad bytes
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if _, repeated := fields[key]; err != nil || !ok || repeated {
			return nil, false
		}
		var value json.RawMessage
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

// decodePiRevision is as strict about loaded_revision as pi-event: exactly these
// members, none repeated or renamed by case, and a valid value in each.
func decodePiRevision(data []byte) (pisource.Revision, bool) {
	var revision pisource.Revision
	members, ok := decodePiObject(data)
	names := []string{"projection_digest", "canonical_digest", "bootstrap_version", "binding_id", "runtime_root", "primary_sha256"}
	if !ok || len(members) != len(names) || slices.ContainsFunc(names, func(name string) bool { return members[name] == nil }) {
		return revision, false
	}
	return revision, json.Unmarshal(data, &revision) == nil && revision.Valid()
}

// authorizePiQuiet applies the pi-event authority check to the revision the
// extension loaded, so code left over from before an update is refused.
func authorizePiQuiet(ctx context.Context, selector string, revision pisource.Revision) (*sessionquiet.Store, error) {
	gate, _, _, _, err := piauthority.Open(ctx, selector, revision)
	if err != nil {
		return nil, err
	}
	// The same root pi-event reads levels from.
	return sessionquiet.New(gate.Binding.ControlRoot), nil
}
