package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

func openCodeQuietOwned(t *testing.T) runtimeProfileInput {
	return runtimeProfileInput{Protocol: 1, Origin: strings.Repeat("a", 64), ControlRoot: filepath.Join(t.TempDir(), "control")}
}

func callOpenCodeQuiet(t *testing.T, owned runtimeProfileInput, frame string, hold func(context.Context, runtimeProfileInput) (*runtimeImageLease, error)) string {
	t.Helper()
	var out bytes.Buffer
	if code := openCodeQuietOperation(context.Background(), []string{"--protocol", "1"}, io.NopCloser(strings.NewReader(frame)), &out, owned, hold); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	return out.String()
}

func liveHostImage(_ context.Context, _ runtimeProfileInput) (*runtimeImageLease, error) {
	return &runtimeImageLease{}, nil
}

func TestOpenCodeQuietSetsLevel(t *testing.T) {
	owned := openCodeQuietOwned(t)
	out := callOpenCodeQuiet(t, owned, `{"protocol":1,"origin":"`+owned.Origin+`","sessionID":"ses_root","level":"quiet"}`+"\n", liveHostImage)
	if out != `{"status":"applied"}`+"\n" {
		t.Fatalf("receipt %q", out)
	}
	if got := sessionquiet.New(owned.ControlRoot).Level("opencode", "ses_root"); got != sessionquiet.Quiet {
		t.Fatalf("level %q", got)
	}
}

func TestOpenCodeQuietRejectsBadOrigin(t *testing.T) {
	owned := openCodeQuietOwned(t)
	frame := func(origin, level string) string {
		return `{"protocol":1,"origin":"` + origin + `","sessionID":"ses_root","level":"` + level + `"}`
	}
	deadHost := func(context.Context, runtimeProfileInput) (*runtimeImageLease, error) { return nil, errors.New("gone") }
	for _, c := range []struct {
		name, frame string
		hold        func(context.Context, runtimeProfileInput) (*runtimeImageLease, error)
		want        string
	}{
		{"other origin", frame(strings.Repeat("b", 64), "quiet"), liveHostImage, "not_registered"},
		{"host image not live", frame(owned.Origin, "quiet"), deadHost, "not_registered"},
		{"unknown level", frame(owned.Origin, "loud"), liveHostImage, "invalid_frame"},
		{"extra key", `{"protocol":1,"origin":"` + owned.Origin + `","sessionID":"ses_root","level":"quiet","x":1}`, liveHostImage, "invalid_frame"},
	} {
		out := callOpenCodeQuiet(t, owned, c.frame, c.hold)
		if out != `{"status":"rejected","reason":"`+c.want+`"}`+"\n" {
			t.Fatalf("%s: receipt %q", c.name, out)
		}
	}
	if got := sessionquiet.New(owned.ControlRoot).Level("opencode", "ses_root"); got != sessionquiet.Notify {
		t.Fatalf("level changed to %q", got)
	}
	var out bytes.Buffer
	openCodeQuietOperation(context.Background(), []string{"--protocol", "2"}, io.NopCloser(strings.NewReader("{}")), &out, owned, liveHostImage)
	if out.String() != `{"status":"rejected","reason":"invalid_command"}`+"\n" {
		t.Fatalf("args receipt %q", out.String())
	}
}
