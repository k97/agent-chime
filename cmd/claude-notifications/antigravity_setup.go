package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/777genius/agent-notifications/internal/antigravityinstall"
)

// parseAntigravitySetupArgs takes setup-gemini's flags minus --gemini-home and --chat-quiet.
func parseAntigravitySetupArgs(args []string) (antigravityinstall.Request, error) {
	if len(args) == 0 {
		return antigravityinstall.Request{}, errors.New("usage: setup-antigravity install|update|remove|recover [flags]")
	}
	r := antigravityinstall.DefaultRequest(antigravityinstall.Action(args[0]))
	f := flag.NewFlagSet("setup-antigravity "+args[0], flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&r.ControlRoot, "control-root", r.ControlRoot, "managed control root")
	f.StringVar(&r.RuntimeRoot, "runtime-root", r.RuntimeRoot, "managed runtime directory")
	f.StringVar(&r.BinarySource, "binary", r.BinarySource, "local executable for this platform to own")
	f.StringVar(&r.NativeSource, "native-app", r.NativeSource, "trusted macOS ClaudeNotifier.app source for desktop delivery")
	f.StringVar(&r.HomeDir, "home", r.HomeDir, "home used for the default Antigravity config")
	f.StringVar(&r.ConfigRoot, "config-root", r.ConfigRoot, "explicit Antigravity config directory holding hooks.json")
	f.BoolVar(&r.Desktop, "desktop", false, "opt in to desktop notifications")
	f.BoolVar(&r.Webhook, "webhook", false, "opt in to webhook notifications")
	if err := f.Parse(args[1:]); err != nil {
		return r, err
	}
	if f.NArg() != 0 {
		return r, errors.New("unexpected positional argument")
	}
	channelsSet := false
	f.Visit(func(flag *flag.Flag) {
		if flag.Name == "desktop" || flag.Name == "webhook" {
			channelsSet = true
		}
	})
	if (r.Action == antigravityinstall.Install || r.Action == antigravityinstall.Update) && !channelsSet {
		return r, errors.New("choose --desktop or --webhook explicitly")
	}
	return r, nil
}

func runAntigravitySetup(args []string, output io.Writer) int {
	r, err := parseAntigravitySetupArgs(args)
	if err != nil {
		_, _ = fmt.Fprintf(output, "setup-antigravity: %v\n", err)
		return 2
	}
	timeout := 30 * time.Second
	if r.GOOS == "darwin" && r.Desktop {
		timeout = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	r.Notice = func(note string) { _, _ = fmt.Fprintf(output, "setup-antigravity: %s\n", note) }
	if err := antigravityinstall.Apply(ctx, r); err != nil {
		_, _ = fmt.Fprintf(output, "setup-antigravity: %v\n", err)
		return 1
	}
	if _, err := fmt.Fprintf(output, "Antigravity notifications %s complete\n", r.Action); err != nil {
		return 1
	}
	return 0
}

func antigravitySetupMain(args []string) int {
	return runAntigravitySetup(args, os.Stderr)
}
