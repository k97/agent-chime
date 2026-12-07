package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/internal/codexsetup"
	"github.com/777genius/agent-notifications/internal/desktopinstall"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// helperID is the identifier of Agent Chime's notification helper.
const helperID = "io.github.k97.agent-chime.notifier"

// The record's names for Claude Code's hooks (the original's own name, reused)
// and for the runtime the app prepares before Claude Code's first setup.
const (
	claudeConsumerID      = "claude-hooks"
	preparationConsumerID = "agent-chime-runtime-preparation"
)

// bundleDir is the engine bundle inside the app, <app>/Contents/Resources/engine,
// or "" if missing. AGENT_CHIME_ENGINE_BUNDLE overrides it outside release builds.
func bundleDir() string {
	dir := os.Getenv("AGENT_CHIME_ENGINE_BUNDLE")
	if dir == "" || release == "yes" {
		exe, err := os.Executable()
		if err != nil {
			return ""
		}
		dir = filepath.Join(filepath.Dir(filepath.Dir(exe)), "Resources", "engine")
	}
	if !filepath.IsAbs(dir) || !isDir(dir) {
		return ""
	}
	return dir
}

// engineBinary is the bundle's engine for goos/goarch, "" if absent.
func engineBinary(bundle, goos, goarch string) string {
	bin := filepath.Join(bundle, "bin", engineName(goos, goarch))
	if info, err := os.Stat(bin); bundle == "" || err != nil || info.IsDir() {
		return ""
	}
	return bin
}

// engineName is the engine's file name for goos/goarch.
func engineName(goos, goarch string) string {
	return "claude-notifications-" + goos + "-" + goarch
}

// ask runs an engine for one short answer.
func ask(run engine.Runner, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return run(ctx, bin, nil, args...)
}

// originalHere is the one place that decides whether the original
// installation is here, which Agent Chime then leaves alone for every agent.
// Files first, so a hit runs nothing: the original's Claude Code plugin; its
// Codex plugin enabled in Codex; or Agent Chime's Codex hook commands with no
// Codex entry in a readable record, which only the original's releases 1.42.0
// to 1.43.1 leave (they wrote none; Agent Chime writes both in one transaction,
// so not while one is pending: an interrupted setup of ours must stay
// repairable). Then the record.
func originalHere(l installruntime.Ledger, pending bool, readErr error, home, goos, goarch string, run engine.Runner) bool {
	codexHome := engine.AgentDir("codex", home, os.Getenv)
	if plugin, _ := engine.PluginEnabled(filepath.Join(codexHome, "config.toml")); plugin || engine.ClaudePluginInstalled(home, os.Getenv) {
		return true
	}
	codexRecorded := slices.ContainsFunc(slices.Collect(maps.Keys(l.Consumers)), func(id string) bool { return strings.HasPrefix(id, "codex:") })
	if readErr == nil && !pending && !codexRecorded && codexsetup.HasManagedHooks(codexHome) {
		return true
	}
	return originalInstalled(l, goos, goarch, run)
}

// originalInstalled reports whether the record was written by the original
// installation, which Agent Chime then leaves alone for every agent. A record
// with no consumer is no one's. Its helper's identifier decides; with none, or
// one that cannot be read, the first agent engine recorded answering the probe
// does: Codex, Gemini CLI and OpenCode first, as their engines stay put; then
// Claude Code, whose folder Claude may delete; then the prepared runtime, an
// entry a failed setup can leave behind. An engine file that is gone is
// skipped. One that does not answer as ours is the original's, and so is a
// record with no agent engine left: Agent Chime writes no other consumers,
// and its desktop records carry its helper.
func originalInstalled(l installruntime.Ledger, goos, goarch string, run engine.Runner) bool {
	if len(l.Consumers) == 0 {
		return false
	}
	if l.Native != nil {
		if id := plistID(filepath.Join(l.Native.Path, "Contents", "Info.plist")); id != "" {
			return id != helperID
		}
	}
	late := func(id string) int { return slices.Index([]string{claudeConsumerID, preparationConsumerID}, id) }
	for _, id := range slices.SortedFunc(maps.Keys(l.Consumers), func(a, b string) int { return cmp.Or(late(a)-late(b), strings.Compare(a, b)) }) {
		c, bin := l.Consumers[id], ""
		switch {
		// Codex's commands are shell lines; each of these keeps its engine under its own root.
		case strings.HasPrefix(id, "codex:") || id == claudeConsumerID || id == preparationConsumerID:
			if c.RuntimeRoot != "" {
				bin = filepath.Join(c.RuntimeRoot, "bin", engineName(goos, goarch))
			}
		case id == desktopinstall.OpenCodeConsumerID || id == desktopinstall.GeminiConsumerID:
			if len(c.Commands) > 0 {
				bin = c.Commands[0]
			}
		default: // never run another consumer's command, such as an MCP client's
			continue
		}
		if !filepath.IsAbs(bin) { // a relative one would be found from the working directory
			continue
		}
		if _, err := os.Stat(bin); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		out, err := ask(run, bin, "test-notification", "--probe")
		return err != nil || strings.TrimSpace(out) != engine.ProbeReply
	}
	return true
}

// newerRecorded reports whether the record's engine says it is newer than the
// bundle, for the agent recorded as consumer. Claude Code asks only its own
// engine, under its plugin's folder: the record's root may hold another.
// Others ask the OpenCode or Gemini CLI consumer's engine, else the runtime
// root's, laid out as OpenCode and Gemini CLI do, then as Codex does.
func newerRecorded(l installruntime.Ledger, consumer, bundle, goos, goarch string, run engine.Runner) bool {
	var asks []string
	switch {
	case consumer == claudeConsumerID:
		if root := l.Consumers[consumer].RuntimeRoot; filepath.IsAbs(root) {
			asks = []string{filepath.Join(root, "bin", engineName(goos, goarch))}
		}
	case l.RuntimeRoot != "":
		asks = []string{filepath.Join(l.RuntimeRoot, engineName(goos, goarch)), filepath.Join(l.RuntimeRoot, "bin", engineName(goos, goarch))}
		for _, id := range []string{desktopinstall.OpenCodeConsumerID, desktopinstall.GeminiConsumerID} {
			if c := l.Consumers[id]; len(c.Commands) > 0 && filepath.IsAbs(c.Commands[0]) {
				asks = c.Commands[:1]
				break
			}
		}
	}
	for _, bin := range asks {
		if out, err := ask(run, bin, "--version"); err == nil { // "claude-notifications v2.0.0"
			fields := strings.Fields(out)
			// Fails open on purpose: an unreadable version does not block setup; "-alpha.N" suffixes compare equal.
			return len(fields) > 0 && engine.Newer(strings.TrimPrefix(fields[len(fields)-1], "v"), engine.PluginVersion(bundle))
		}
	}
	return false // no engine to ask: nothing to protect from a downgrade
}

// helperNotice warns, before Set up runs, that the shared record's active
// helper is not ours: setup replaces it for every agent set up there.
func helperNotice(controlRoot string) string {
	l, _, err := installruntime.ReadOwnership(controlRoot)
	if err != nil || l.Native == nil {
		return ""
	}
	return noticeFor(plistID(filepath.Join(l.Native.Path, "Contents", "Info.plist")))
}

// noticeFor counts a helper whose identifier cannot be read as not ours.
func noticeFor(id string) string {
	if id == helperID {
		return ""
	}
	return "Another notification helper is active on this Mac. Set up replaces it with Agent Chime's for every agent set up there."
}

// plistID reads CFBundleIdentifier from an XML Info.plist, "" if unreadable.
// shortcut: a binary plist reads as ""; parse those too if a helper ever ships one.
func plistID(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	d, key := xml.NewDecoder(bytes.NewReader(data)), false
	for {
		tok, err := d.Token()
		if err != nil {
			return ""
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		var text string
		if start.Name.Local == "key" || start.Name.Local == "string" {
			if d.DecodeElement(&text, &start) != nil {
				return ""
			}
		}
		if key && start.Name.Local == "string" {
			return strings.TrimSpace(text)
		}
		key = start.Name.Local == "key" && text == "CFBundleIdentifier"
	}
}
