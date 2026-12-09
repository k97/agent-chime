package main

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// alertVolumeSilent says whether macOS alert volume is 0. Notification sounds
// play at alert volume, so at 0 every banner is silent while apps that play
// their own audio are still heard. It only reads the setting. Any error,
// timeout or other output is unknown and reads as false: unknown shows nothing.
func alertVolumeSilent(goos string, run func(ctx context.Context, name string, args ...string) (string, error)) bool {
	if goos != "darwin" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := run(ctx, "osascript", "-e", "alert volume of (get volume settings)")
	if err != nil {
		return false
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	return err == nil && n == 0
}

// runOutput runs a program without a shell and returns its stdout only, so
// anything osascript writes to stderr cannot spoil the number.
func runOutput(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return string(out), err
}

// AlertVolumeSilent is true only when macOS alert volume reads exactly 0.
func (a *App) AlertVolumeSilent() bool {
	return alertVolumeSilent(a.os(), runOutput)
}
