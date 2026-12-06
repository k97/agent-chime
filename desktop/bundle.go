package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// helperID is the identifier of Agent Chime's notification helper.
const helperID = "io.github.k97.agent-chime.notifier"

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
	bin := enginePath(bundle, goos, goarch)
	if info, err := os.Stat(bin); bundle == "" || err != nil || info.IsDir() {
		return ""
	}
	return bin
}

// enginePath is where an engine bundle or runtime root keeps its engine.
func enginePath(root, goos, goarch string) string {
	return filepath.Join(root, "bin", "claude-notifications-"+goos+"-"+goarch)
}

// ask runs an engine for one short answer.
func ask(run engine.Runner, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return run(ctx, bin, nil, args...)
}

// originalInstalled reports whether the record was written by the original
// installation, which Agent Chime then leaves alone for every agent. A record
// with no consumer is no one's. Its helper's identifier decides; with none, or
// one that cannot be read, the first consumer's engine answering the probe
// does. An engine that does not answer as ours, or none to ask, is the original's.
func originalInstalled(l installruntime.Ledger, goos, goarch string, run engine.Runner) bool {
	if len(l.Consumers) == 0 {
		return false
	}
	if l.Native != nil {
		if id := plistID(filepath.Join(l.Native.Path, "Contents", "Info.plist")); id != "" {
			return id != helperID
		}
	}
	for _, id := range slices.Sorted(maps.Keys(l.Consumers)) {
		c, bin := l.Consumers[id], ""
		switch {
		case strings.HasPrefix(id, "codex:"): // its commands are shell lines
			if c.RuntimeRoot != "" {
				bin = enginePath(c.RuntimeRoot, goos, goarch)
			}
		case len(c.Commands) > 0:
			bin = c.Commands[0]
		}
		if !filepath.IsAbs(bin) { // a relative one would be found from the working directory
			continue
		}
		out, err := ask(run, bin, "test-notification", "--probe")
		return err != nil || strings.TrimSpace(out) != engine.ProbeReply
	}
	return true
}

// newerRecorded reports whether the record's engine says it is newer than the
// bundle; false when it cannot be asked.
func newerRecorded(l installruntime.Ledger, bundle, goos, goarch string, run engine.Runner) bool {
	if l.RuntimeRoot == "" {
		return false
	}
	out, err := ask(run, enginePath(l.RuntimeRoot, goos, goarch), "--version") // "claude-notifications v2.0.0"
	fields := strings.Fields(out)
	return err == nil && len(fields) > 0 && engine.Newer(strings.TrimPrefix(fields[len(fields)-1], "v"), engine.PluginVersion(bundle))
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
