package main

import (
	"testing"
)

// The desktop app's install() argument list for Gemini, minus --gemini-home.
func TestSetupArgsMatchDesktop(t *testing.T) {
	desktop := []string{"install", "--binary", "/TEST/engine", "--desktop", "--native-app", "/TEST/bundle/bin/ClaudeNotifier.app",
		"--control-root", "/TEST/control", "--runtime-root", "/TEST/control/runtime", "--home", "/TEST/home"}
	r, err := parseAntigravitySetupArgs(desktop)
	if err != nil {
		t.Fatal(err)
	}
	if r.BinarySource != "/TEST/engine" || !r.Desktop || r.Webhook || r.NativeSource != "/TEST/bundle/bin/ClaudeNotifier.app" ||
		r.ControlRoot != "/TEST/control" || r.RuntimeRoot != "/TEST/control/runtime" || r.HomeDir != "/TEST/home" {
		t.Fatalf("parsed %+v", r)
	}
	if r, err = parseAntigravitySetupArgs(append(desktop, "--config-root", "/TEST/cfg", "--webhook")); err != nil || r.ConfigRoot != "/TEST/cfg" || !r.Webhook {
		t.Fatalf("config root: %+v %v", r, err)
	}
	if _, err := parseAntigravitySetupArgs(append(desktop, "--gemini-home", "/g")); err == nil {
		t.Fatal("accepted --gemini-home")
	}
	if _, err := parseAntigravitySetupArgs([]string{"install", "--control-root", "/TEST/control"}); err == nil {
		t.Fatal("install without a channel choice accepted")
	}
}
