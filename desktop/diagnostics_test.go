package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/internal/testenv"
)

// The report names what is wrong, quotes only warnings and errors, leaks no secret and writes nothing.
func TestReport(t *testing.T) {
	home := t.TempDir()
	testenv.Set(t, home)
	root := filepath.Join(home, "engine")
	log := strings.Join([]string{
		`[2026-12-03 10:00:00] [INFO] PID:1: a private message`,
		`[2026-12-03 10:00:01] [WARN] PID:1: ClaudeNotifier permission denied on macOS`,
		`[2026-12-03 10:00:02] [ERROR] webhook https://hooks.slack.com/services/T0/B0/abc123 failed, token=hunter2 for jo@example.com`,
		`[2026-12-03 10:00:03] [WARN] Transcript file not found: ` + home + `/.claude/projects/-Users-jo-Work-secret/0123456789abcdef0123456789abcdef.jsonl`,
	}, "\n")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notification-debug.log"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(context.Context, string, []string, ...string) (string, error) {
		return "claude-notifications v9\n", nil
	}
	installs := []engine.Install{{Agent: "claude", Root: root, State: engine.NoHelper}, {Agent: "codex", State: engine.Absent}}
	got := report("test system", "web\nforged", installs, nil, nil, home, func(string) string { return "" }, run)
	for _, want := range []string{
		"Claude Code: the notification helper is not installed", "Codex: engine not found",
		"Claude Code: plugin not listed in the user settings", "Version: claude-notifications v9", "Folder: ~" + string(filepath.Separator) + "engine",
		"permission denied", "webhook <url> failed, token=<redacted> for <email>", "projects/-<folder>/<redacted>.jsonl",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, leak := range []string{"private message", "hooks.slack.com", "hunter2", "jo@example.com", "Work-secret", "forged", home} {
		if strings.Contains(got, leak) {
			t.Errorf("leaked %q in\n%s", leak, got)
		}
	}
	view, err := settings.Peek(root, "claude")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(view.Path); !os.IsNotExist(err) {
		t.Errorf("diagnostics created the settings file %s: %v", view.Path, err)
	}
	if !strings.Contains(got, "Claude Code: desktop on") {
		t.Errorf("no settings in\n%s", got)
	}
}

// Neither the stored webhook address nor an engine log line quoting it, as written
// or as net/url quotes it, shows its secret part.
func TestDiagnosticsHideWebhookAddress(t *testing.T) {
	home := t.TempDir()
	testenv.Set(t, home)
	root := filepath.Join(home, "engine")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	const stored = "https://hooks.example.invalid/services/secret"
	view, err := settings.LoadDelivery(root, "", "darwin")
	if err != nil {
		t.Fatal(err)
	}
	value, _ := json.Marshal(stored)
	view, err = settings.SaveDelivery(root, "", "darwin", view.Revision, []settings.DeliveryChange{{Key: "webhook.url", Value: value}})
	if err != nil {
		t.Fatal(err)
	}
	if file, err := os.ReadFile(view.Path); err != nil || !strings.Contains(string(file), stored) {
		t.Fatalf("the address was not stored: %v", err)
	}
	log := []string{"[2026-12-03 10:00:00] [ERROR] webhook " + stored + " failed"}
	quote := func(op, address string) {
		err := &url.Error{Op: op, URL: address, Err: errors.New("no route")}
		log = append(log, "[2026-12-03 10:00:01] [ERROR] Webhook failed: "+err.Error())
	}
	for _, address := range []string{
		stored,
		"https://hooks.example.invalid/a'secret",
		`https://hooks.example.invalid/x?t=a"secret`,
		"https://hooks.example.invalid/a b/secret",
	} {
		quote("Post", address)
	}
	quote("parse", "hooks.example.invalid/%zz/secret") // no scheme
	quote("parse", ":secret")
	log = append(log, "[2026-12-03 10:00:02] [WARN] rejected https://hooks.example.invalid/a'secret")
	if err := os.WriteFile(filepath.Join(root, "notification-debug.log"), []byte(strings.Join(log, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(context.Context, string, []string, ...string) (string, error) { return "v9\n", nil }
	got := report("test system", "web", []engine.Install{{Agent: "claude", Root: root, State: engine.Ready}}, nil, nil, home, func(string) string { return "" }, run)
	if strings.Contains(got, "secret") {
		t.Errorf("leaked the address in\n%s", got)
	}
	if !strings.Contains(got, "no route") {
		t.Errorf("the quoted lines lost their cause:\n%s", got)
	}
}

func TestTidy(t *testing.T) {
	for in, want := range map[string]string{
		"File: /Users/jo smith/Library/x.json": "File: ~/Library/x.json",
		`C:\Users\Jo Smith\AppData`:            `~\AppData`,
		"/home/jo: permission denied":          "~: permission denied",
		"/opt/engine":                          "/opt/engine",
	} {
		if got := tidy(in, ""); got != want {
			t.Errorf("tidy(%q) = %q, want %q", in, got, want)
		}
	}
}
