package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/agentnotify/piauthority"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

func piQuietSelector(dir string) string {
	return filepath.Join(dir, "agent-notify-"+strings.Repeat("a", 64)+".json")
}

func piQuietFrame(pid int, session, level string) string {
	return fmt.Sprintf(`{"piPid":%d,"sessionId":%q,"level":%q}`, pid, session, level)
}

func callPiQuiet(t *testing.T, args []string, frame string, authorize piQuietAuthority) string {
	t.Helper()
	var out bytes.Buffer
	if code := runPiQuiet(args, io.NopCloser(strings.NewReader(frame)), &out, authorize); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	return out.String()
}

func TestPiQuietAppliesLevelForItsParent(t *testing.T) {
	store := sessionquiet.New(filepath.Join(t.TempDir(), "control"))
	selector := piQuietSelector(t.TempDir())
	out := callPiQuiet(t, []string{"--binding", selector}, piQuietFrame(os.Getppid(), "native-session", "quiet")+"\n",
		func(_ context.Context, got string) (*sessionquiet.Store, error) {
			if got != selector {
				t.Fatalf("selector = %q", got)
			}
			return store, nil
		})
	if out != `{"status":"applied"}`+"\n" {
		t.Fatalf("output = %q", out)
	}
	if got := store.Level("pi", "native-session"); got != sessionquiet.Quiet {
		t.Fatalf("level = %q", got)
	}
}

func TestPiQuietRejectsAndWritesNothing(t *testing.T) {
	parent := os.Getppid()
	valid := piQuietFrame(parent, "native-session", "mute_all")
	binding := []string{"--binding", piQuietSelector(t.TempDir())}
	for name, c := range map[string]struct {
		args   []string
		frame  string
		reason string
	}{
		"wrong pid":        {binding, piQuietFrame(parent+100000, "native-session", "mute_all"), "caller_mismatch"},
		"pid as text":      {binding, fmt.Sprintf(`{"piPid":"%d","sessionId":"native-session","level":"mute_all"}`, parent), "caller_mismatch"},
		"no args":          {nil, valid, "invalid_arguments"},
		"relative binding": {[]string{"--binding", "relative"}, valid, "invalid_arguments"},
		"wrong locator":    {[]string{"--binding", filepath.Join(t.TempDir(), "wrong.json")}, valid, "invalid_arguments"},
		"unknown field":    {binding, strings.Replace(valid, "{", `{"extra":1,`, 1), "invalid_arguments"},
		"duplicate field":  {binding, strings.Replace(valid, "{", `{"level":"notify",`, 1), "invalid_arguments"},
		"field case":       {binding, strings.Replace(valid, "sessionId", "sessionID", 1), "invalid_arguments"},
		"missing field":    {binding, fmt.Sprintf(`{"piPid":%d,"level":"mute_all"}`, parent), "invalid_arguments"},
		"trailing data":    {binding, valid + "{}", "invalid_arguments"},
		"not an object":    {binding, `[]`, "invalid_arguments"},
		"empty input":      {binding, "", "invalid_arguments"},
		"oversized input":  {binding, valid + strings.Repeat(" ", 64<<10), "invalid_arguments"},
		"bad level":        {binding, piQuietFrame(parent, "native-session", "loud"), "invalid_arguments"},
		"unknown session":  {binding, piQuietFrame(parent, "unknown", "mute_all"), "invalid_arguments"},
		"control in id":    {binding, piQuietFrame(parent, "a\nb", "mute_all"), "invalid_arguments"},
		"invalid utf8":     {binding, strings.Replace(valid, "native-session", "native-\xff", 1), "invalid_arguments"},
	} {
		t.Run(name, func(t *testing.T) {
			out := callPiQuiet(t, c.args, c.frame, func(context.Context, string) (*sessionquiet.Store, error) {
				t.Error("rejected input reached authority")
				return nil, errors.New("unreachable")
			})
			if want := `{"status":"rejected","reason":"` + c.reason + `"}` + "\n"; out != want {
				t.Fatalf("output = %q, want %q", out, want)
			}
		})
	}
}

func TestPiQuietReportsAuthorityAndStoreFailures(t *testing.T) {
	args := []string{"--binding", piQuietSelector(t.TempDir())}
	frame := piQuietFrame(os.Getppid(), "native-session", "quiet")
	control := filepath.Join(t.TempDir(), "control")
	for reason, authorize := range map[string]piQuietAuthority{
		"authority_denied": func(context.Context, string) (*sessionquiet.Store, error) {
			return sessionquiet.New(control), errors.New("TEST denied")
		},
		"store_unavailable": func(context.Context, string) (*sessionquiet.Store, error) { return nil, nil },
		"internal_error":    func(context.Context, string) (*sessionquiet.Store, error) { panic("TEST") },
	} {
		if out := callPiQuiet(t, args, frame, authorize); out != `{"status":"rejected","reason":"`+reason+`"}`+"\n" {
			t.Fatalf("%s: output = %q", reason, out)
		}
	}
	if _, err := os.Stat(control); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("denied call wrote a store: %v", err)
	}
}

// A runtime file alone, forged or left behind, must not authorize a write.
func TestPiQuietInstalledAuthorityRefusesUnboundSelector(t *testing.T) {
	dir := t.TempDir()
	if _, err := authorizePiQuiet(context.Background(), piQuietSelector(dir)); err == nil {
		t.Fatal("missing runtime file authorized")
	}
	forged := `{"schema_version":1,"loaded_revision":{"binding_id":"binding","bootstrap_version":1}}`
	if err := os.WriteFile(filepath.Join(dir, piauthority.RuntimeFile), []byte(forged), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := authorizePiQuiet(context.Background(), piQuietSelector(dir)); !errors.Is(err, piauthority.ErrDenied) {
		t.Fatalf("forged runtime file: %v", err)
	}
}
