package main

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeApps stands in for osascript and open: copies is how many copies run;
// a quit closes them unless the app refuses.
func fakeApps(copies *int, refuses bool, calls *[]string) func(context.Context, string, []string, ...string) (string, error) {
	return func(_ context.Context, bin string, _ []string, args ...string) (string, error) {
		switch {
		case bin == "/usr/bin/osascript" && len(args) >= 5 && args[4] == "ai.opencode.desktop":
			n := *copies
			if len(args) == 6 && args[5] == "quit" {
				*calls = append(*calls, "quit")
				if !refuses {
					*copies = 0
				}
			}
			return strconv.Itoa(n) + "\n", nil
		case bin == "/usr/bin/open" && slices.Equal(args, []string{"-b", "ai.opencode.desktop"}):
			*calls = append(*calls, "open")
			*copies = 1
			return "", nil
		}
		return "", errors.New("unexpected run " + bin + " " + strings.Join(args, " "))
	}
}

func TestRestartOpenCode(t *testing.T) {
	wait, poll := restartWait, restartPoll
	restartWait, restartPoll = 50*time.Millisecond, time.Millisecond
	t.Cleanup(func() { restartWait, restartPoll = wait, poll })
	copies, asked := 1, 0
	var calls []string
	a := &App{goos: "darwin", run: fakeApps(&copies, false, &calls), confirm: func() bool { asked++; return true }}

	if !a.CanRestart("opencode") {
		t.Fatal("an open OpenCode app can restart")
	}
	for _, agent := range []string{"gemini", "antigravity", "codex", "claude"} {
		if a.CanRestart(agent) { // a CLI: the app never runs osascript for it
			t.Fatalf("%s offered Restart", agent)
		}
	}
	if got, err := a.Restart("opencode"); err != nil || got != "OpenCode restarted." || asked != 1 || !slices.Equal(calls, []string{"quit", "open"}) {
		t.Fatalf("Restart = %q, %v; asked %d; calls %q", got, err, asked, calls)
	}

	// Cancelled: nothing quits.
	calls, a.confirm = nil, func() bool { return false }
	if got, err := a.Restart("opencode"); err != nil || got != "" || len(calls) != 0 {
		t.Fatalf("cancelled: %q, %v, %q", got, err, calls)
	}

	// The app stays open (its own save prompt was cancelled): never reopened.
	calls, a.confirm, a.run = nil, func() bool { return true }, fakeApps(&copies, true, &calls)
	if got, err := a.Restart("opencode"); err != nil || got != "OpenCode is still open. Quit it yourself, then open it again." || !slices.Equal(calls, []string{"quit"}) {
		t.Fatalf("refused: %q, %v, %q", got, err, calls)
	}

	// Closed since the result showed: not asked, not opened.
	copies, calls, a.confirm = 0, nil, func() bool { t.Fatal("asked"); return false }
	if a.CanRestart("opencode") {
		t.Fatal("a closed app offered Restart")
	}
	if got, err := a.Restart("opencode"); err != nil || got != "OpenCode is not open. It uses Agent Chime the next time it opens." || len(calls) != 0 {
		t.Fatalf("closed: %q, %v, %q", got, err, calls)
	}

	// Never another agent, nor off macOS.
	if _, err := a.Restart("gemini"); err == nil || err.Error() != "Agent Chime can't restart Gemini CLI." {
		t.Fatalf("gemini: %v", err)
	}
	copies, a.goos = 1, "windows"
	if a.CanRestart("opencode") {
		t.Fatal("Restart offered on Windows")
	}
	if _, err := a.Restart("opencode"); err == nil {
		t.Fatal("Restart ran on Windows")
	}
}

// A stuck osascript must not hold up the setup run, which waits on CanRestart.
func TestCanRestartGivesUpOnAStuckLook(t *testing.T) {
	limit := lookLimit
	lookLimit = 20 * time.Millisecond
	t.Cleanup(func() { lookLimit = limit })
	a := &App{goos: "darwin", run: func(ctx context.Context, _ string, _ []string, _ ...string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}
	start := time.Now()
	if a.CanRestart("opencode") || time.Since(start) > time.Second {
		t.Fatalf("CanRestart waited %v", time.Since(start))
	}
}
