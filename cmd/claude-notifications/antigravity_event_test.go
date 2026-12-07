package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/notifier"
)

func runEvent(t *testing.T, args []string, stdin string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	code := runAntigravityEvent(args, io.NopCloser(strings.NewReader(stdin)), &out)
	return out.String(), code
}

func stopFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../internal/antigravitysource/testdata/stop.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func flags(root string) []string { return []string{"--control-root", root, "--binding", "nonce"} }

func TestEventBadInputQuiet(t *testing.T) {
	root := t.TempDir()
	for name, tc := range map[string]struct {
		args  []string
		stdin string
	}{
		"empty":         {flags(root), ""},
		"not json":      {flags(root), "not json"},
		"2 MiB payload": {flags(root), strings.Repeat("x", 2<<20)},
		"missing flags": {nil, stopFixture(t)},
		"one flag":      {[]string{"--control-root", root}, stopFixture(t)},
		"repeated flag": {[]string{"--binding", "a", "--binding", "b"}, stopFixture(t)},
		"relative root": {flags("relative"), stopFixture(t)},
	} {
		t.Run(name, func(t *testing.T) {
			if out, code := runEvent(t, tc.args, tc.stdin); out != "{}\n" || code != 0 {
				t.Fatalf("got %q, %d", out, code)
			}
		})
	}
}

func TestEventNoRegistrationQuiet(t *testing.T) {
	if out, code := runEvent(t, flags(t.TempDir()), stopFixture(t)); out != "{}\n" || code != 0 {
		t.Fatalf("got %q, %d", out, code)
	}
}

func TestEventIgnoresClaudeEnv(t *testing.T) {
	t.Setenv("CLAUDE_PLUGIN_ROOT", filepath.Join(t.TempDir(), "claude-plugin"))
	t.Setenv("CLAUDE_CODE_SESSION_ID", "claude-session")
	root := t.TempDir()
	g := antigravityGateFor(root, "nonce", "/bin/agy-test", installruntime.PolicySnapshot{})
	if g.args.ControlRoot != root || g.args.Binding != "nonce" {
		t.Fatalf("gate took %+v", g.args)
	}
	if out, code := runEvent(t, flags(root), stopFixture(t)); out != "{}\n" || code != 0 {
		t.Fatalf("got %q, %d", out, code)
	}
}

func TestEventReturnsByBudgetWhenWorkBlocks(t *testing.T) {
	var out bytes.Buffer
	release := make(chan struct{})
	defer close(release)
	started := time.Now()
	code := runAntigravityEventWith(flags(t.TempDir()), io.NopCloser(strings.NewReader(stopFixture(t))), &out,
		func(context.Context, antigravityEventArgs, []byte, notification.Deadline, notifier.SystemBootClock) {
			<-release
		})
	if elapsed := time.Since(started); elapsed > 4500*time.Millisecond {
		t.Fatalf("did not return by the budget: %s", elapsed)
	}
	if code != 0 || out.String() != "{}\n" {
		t.Fatalf("got %q, %d", out.String(), code)
	}
}
