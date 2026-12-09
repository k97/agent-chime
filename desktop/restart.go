package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// restartApps are the agents with a desktop app that loads Agent Chime's setup
// when it starts, by bundle ID. Never by name: Gemini.app is the Gemini chat
// app and Claude.app is Claude Desktop, neither the CLI the setup is for.
var restartApps = map[string]string{"opencode": "ai.opencode.desktop"}

// How long a quit may take (the app's own save prompts included), how often to
// look, and how long one look may take: a stuck osascript must not hold up a setup.
var restartWait, restartPoll, lookLimit = 30 * time.Second, 250 * time.Millisecond, 5 * time.Second

// appsScript prints how many copies of the app run; with "quit" it first asks
// each to quit as ⌘Q does: the app may ask to save, or refuse. Never a kill.
const appsScript = `ObjC.import("AppKit"); function run(argv) { var a = $.NSRunningApplication.runningApplicationsWithBundleIdentifier(argv[0]); if (argv[1] === "quit") for (var i = 0; i < a.count; i++) a.objectAtIndex(i).terminate; return String(a.count); }`

func (a *App) appsRunning(id string, quit bool) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), lookLimit)
	defer cancel()
	args := []string{"-l", "JavaScript", "-e", appsScript, id}
	if quit {
		args = append(args, "quit")
	}
	out, err := a.runner()(ctx, "/usr/bin/osascript", nil, args...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

// CanRestart says whether the agent's desktop app is open, so the setup result
// offers Restart for it.
func (a *App) CanRestart(agent string) bool {
	id, ok := restartApps[agent]
	if !ok || a.os() != "darwin" {
		return false
	}
	n, err := a.appsRunning(id, false)
	return err == nil && n > 0
}

// Restart asks, then quits the agent's desktop app the normal way and opens it
// again. It returns "" when the user cancels, otherwise the line for the row.
func (a *App) Restart(agent string) (string, error) {
	id, ok := restartApps[agent]
	name := setupAgents[agent]
	if !ok || a.os() != "darwin" {
		return "", fmt.Errorf("Agent Chime can't restart %s.", name)
	}
	n, err := a.appsRunning(id, false)
	if err != nil {
		return "", fmt.Errorf("Could not tell whether %s is open: %w", name, err)
	}
	if n == 0 {
		return name + " is not open. It uses Agent Chime the next time it opens.", nil
	}
	if !a.ask("Restart "+name+"?", name+" quits and opens again, so it loads Agent Chime. If it asks about unsaved work, answer it first.", "Restart") {
		return "", nil
	}
	n, err = a.appsRunning(id, true)
	for deadline := time.Now().Add(restartWait); err == nil && n > 0 && time.Now().Before(deadline); {
		time.Sleep(restartPoll)
		n, err = a.appsRunning(id, false)
	}
	if err != nil {
		return "", fmt.Errorf("Could not quit %s: %w", name, err)
	}
	if n > 0 { // cancelled in the app, or still saving: never reopen over it
		return name + " is still open. Quit it yourself, then open it again.", nil
	}
	if _, err := a.runner()(context.Background(), "/usr/bin/open", nil, "-b", id); err != nil {
		return "", fmt.Errorf("%s quit but did not open again: %w", name, err)
	}
	return name + " restarted.", nil
}
