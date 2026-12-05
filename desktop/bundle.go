package main

import (
	"bytes"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"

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
