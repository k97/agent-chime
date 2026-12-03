package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/analyzer"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/testenv"
)

func sampleEnv(t *testing.T) {
	t.Helper()
	testenv.Set(t, t.TempDir())
	t.Setenv("CLAUDE_PLUGIN_ROOT", t.TempDir())
	t.Setenv("AGENT_NOTIFICATIONS_ROOT", t.TempDir())
}

// sample runs the command with a recording sender; nothing reaches the desktop.
func sample(sendErr error, args ...string) (code int, out string, sent []analyzer.Status) {
	var stdout strings.Builder
	code = runSample(args, &stdout, io.Discard, func(_ *config.Config, status analyzer.Status) error {
		sent = append(sent, status)
		return sendErr
	})
	return code, stdout.String(), sent
}

func TestSampleExitCodes(t *testing.T) {
	sampleEnv(t)
	valid := []string{"--agent", "claude", "--status", "question"}
	question := []analyzer.Status{analyzer.StatusQuestion}
	for _, tc := range []struct {
		name    string
		args    []string
		sendErr error
		code    int
		out     string
		sent    []analyzer.Status
	}{
		{name: "probe", args: []string{"--probe"}, out: "agent-chime-engine 1\n"},
		{name: "no arguments", code: 2},
		{name: "unknown agent", args: []string{"--agent", "nobody", "--status", "question"}, code: 2},
		{name: "unsupported agent", args: []string{"--agent", "gemini", "--status", "question"}, code: 2},
		{name: "unknown event", args: []string{"--agent", "claude", "--status", "bogus"}, code: 2},
		{name: "unknown flag", args: append(slices.Clone(valid), "--loud"), code: 2},
		{name: "extra argument", args: append(slices.Clone(valid), "loud"), code: 2},
		{name: "valid claude", args: valid, sent: question},
		{name: "valid codex", args: []string{"--agent", "codex", "--status", "question"}, sent: question},
		{name: "send failure", args: valid, sendErr: errors.New("boom"), code: 1, sent: question},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out, sent := sample(tc.sendErr, tc.args...)
			if code != tc.code || out != tc.out || !slices.Equal(sent, tc.sent) {
				t.Fatalf("code=%d out=%q sent=%v", code, out, sent)
			}
		})
	}
}

func writeSampleConfig(t *testing.T, body string) {
	t.Helper()
	selection, err := config.Resolve(config.SnapshotEnv())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(selection.Path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(selection.Path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSampleSkipsWhenDesktopOff(t *testing.T) {
	sampleEnv(t)
	writeSampleConfig(t, `{"schemaVersion":2,"agents":{"codex":{"notifications":{"desktop":{"enabled":false}}}}}`)
	if code, _, sent := sample(nil, "--agent", "codex", "--status", "question"); code != 3 || len(sent) != 0 {
		t.Fatalf("disabled: code=%d sent=%v", code, sent)
	}
	// The override belongs to codex alone, so the agent selects the profile.
	if code, _, sent := sample(nil, "--agent", "claude", "--status", "question"); code != 0 || len(sent) != 1 {
		t.Fatalf("enabled: code=%d sent=%v", code, sent)
	}
}

func TestSampleInvalidSettingsFail(t *testing.T) {
	sampleEnv(t)
	writeSampleConfig(t, `{`)
	if code, _, sent := sample(nil, "--agent", "claude", "--status", "question"); code != 1 || len(sent) != 0 {
		t.Fatalf("code=%d sent=%v", code, sent)
	}
}

func TestSampleSetsPluginRootForSender(t *testing.T) {
	sampleEnv(t)
	t.Setenv("CLAUDE_PLUGIN_ROOT", "")
	var root string
	code := runSample([]string{"--agent", "claude", "--status", "question"}, io.Discard, io.Discard, func(*config.Config, analyzer.Status) error {
		root = os.Getenv("CLAUDE_PLUGIN_ROOT")
		return nil
	})
	if code != 0 || root != getPluginRoot() || root == "" {
		t.Fatalf("code=%d root=%q", code, root)
	}
}
