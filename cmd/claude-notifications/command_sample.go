package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/777genius/agent-notifications/internal/analyzer"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/notifier"
)

// sampleProbe lets the desktop app tell this engine from the original release.
const sampleProbe = "agent-chime-engine 1"

const sampleUsage = "Usage: agent-notifications test-notification --probe | --agent claude|codex --status <event>"

// runSample sends one test notification with an agent's effective settings.
// Exit codes: 0 sent, 1 failed, 2 usage, 3 desktop notifications are off.
func runSample(args []string, out, errOut io.Writer, send func(*config.Config, analyzer.Status) error) int {
	if len(args) == 1 && args[0] == "--probe" {
		if _, err := fmt.Fprintln(out, sampleProbe); err != nil {
			return 1
		}
		return 0
	}
	usage := func() int {
		_, _ = fmt.Fprintln(errOut, sampleUsage)
		return 2
	}
	flags := flag.NewFlagSet("test-notification", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	agent := flags.String("agent", "", "")
	status := flags.String("status", "", "")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return usage()
	}
	id := config.AgentID(*agent)
	if id != config.AgentClaude && id != config.AgentCodex {
		return usage()
	}
	root := getPluginRoot()
	cfg, err := config.LoadForAgent(root, id)
	if err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return 1
	}
	if _, ok := cfg.GetStatusInfo(*status); !ok {
		return usage()
	}
	// The notifier reports success without sending when desktop is off.
	if !cfg.IsDesktopEnabled() {
		_, _ = fmt.Fprintln(errOut, "desktop notifications are off")
		return 3
	}
	// The notifier locates its native helper through the plugin root.
	if os.Getenv("CLAUDE_PLUGIN_ROOT") == "" {
		_ = os.Setenv("CLAUDE_PLUGIN_ROOT", root) // a valid path cannot be refused
	}
	if err := send(cfg, analyzer.Status(*status)); err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

// sendSample is the real sender: no click action, and it waits for the sound.
func sendSample(cfg *config.Config, status analyzer.Status) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	n := notifier.New(cfg)
	err = n.SendDesktop(status, "Test notification from Agent Chime", "agent-chime-test", cwd, notifier.WithoutFocus())
	return errors.Join(err, n.Close())
}
