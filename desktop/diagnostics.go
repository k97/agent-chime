package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/settings"
)

const (
	logRead  = 256 << 10 // bytes read from the end of an engine log
	logKept  = 20        // warnings and errors quoted per engine
	lineKept = 300       // characters quoted of each
)

var agentNames = map[string]string{"claude": "Claude Code", "codex": "Codex", "opencode": "OpenCode", "cursor": "Cursor CLI", "pi": "Pi", "qoder": "Qoder", "gemini": "Gemini CLI", "antigravity": "Antigravity"}

// Diagnostics describes the app, the system, each engine and the settings in plain
// text for a bug report. It only reads. webview is the page's user agent.
func (a *App) Diagnostics(webview string) string {
	system := runtime.GOOS
	if a.app != nil {
		if info := a.app.Env.Info(); info.OSInfo != nil {
			system = info.OSInfo.Name + " " + info.OSInfo.Version
			if !strings.Contains(info.OSInfo.Branding, info.OSInfo.Version) {
				system = strings.TrimSpace(system + " " + info.OSInfo.Branding)
			}
		}
	}
	a.mu.Lock()
	installs := a.installs
	a.mu.Unlock()
	if installs == nil {
		installs = a.Installs()
	}
	home, _ := os.UserHomeDir()
	observers, observersErr := a.Observers()
	return report(system+", "+runtime.GOARCH, webview, installs, observers, observersErr, home, os.Getenv, a.runner())
}

func report(system, webview string, installs []engine.Install, observers []engine.Observer, observersErr error, home string, getenv func(string) string, run engine.Runner) string {
	// Engines answer one by one in up to 10 s each, so ask them together.
	versions := make([]string, len(installs))
	var wait sync.WaitGroup
	for n, i := range installs {
		if i.State == engine.Absent || i.State == engine.NotDownloaded {
			continue
		}
		wait.Add(1)
		go func() {
			defer wait.Done()
			v, err := i.Version(context.Background(), run)
			if err != nil {
				v = "did not answer: " + scrub(err.Error())
			}
			versions[n] = v
		}()
	}
	wait.Wait()

	var problems, engines, config []string
	for n, i := range installs {
		name := agentNames[i.Agent]
		problem := func(format string, args ...any) {
			problems = append(problems, "- "+name+": "+fmt.Sprintf(format, args...))
		}
		engines = append(engines, "", name+" engine", "  State: "+string(i.State))
		if i.Root != "" {
			engines = append(engines, "  Folder: "+i.Root)
		}
		switch i.State {
		case engine.Absent:
			problem("engine not found")
			continue
		case engine.Original:
			problem("older engine, so Send test is unavailable")
		case engine.NoHelper:
			problem("the notification helper is not installed")
		case engine.NotDownloaded:
			problem("the plugin is installed without its engine, so it may not notify you")
		}
		if versions[n] != "" {
			engines = append(engines, "  Version: "+versions[n])
		}
		hooked, hooks := engine.Registration(i.Agent, home, getenv)
		engines = append(engines, "  Hooks: "+hooks)
		if !hooked {
			problem("%s", hooks)
		}
		written, recent, err := engineLog(filepath.Join(i.Root, "notification-debug.log"))
		if err != nil {
			engines = append(engines, "  Engine log: none")
			problem("no engine log, so no hook has run from this folder")
		} else {
			engines = append(engines, "  Engine log: last written "+written.Format(time.RFC3339))
			if len(recent) > 0 {
				problem("%d recent warnings or errors in the engine log (quoted below)", len(recent))
				engines = append(engines, "  Recent warnings and errors:")
				for _, line := range recent {
					engines = append(engines, "    "+line)
				}
			}
		}

		view, err := settings.Peek(i.Root, i.Agent)
		if err != nil {
			config = append(config, "  "+name+": could not be read: "+scrub(err.Error()))
			problem("the settings could not be read")
			continue
		}
		if len(config) == 0 {
			config = append(config, fmt.Sprintf("  File: %s (%s)", view.Path, view.Source))
		}
		config = append(config, fmt.Sprintf("  %s: desktop %s, sound %s, volume %.0f%%", name, onOff(view.DesktopEnabled), onOff(view.SoundEnabled), view.Volume*100))
		if !view.DesktopEnabled {
			problem("desktop notifications are off")
		}
		for _, e := range view.Events {
			sound := e.Sound[strings.LastIndexAny(e.Sound, `/\`)+1:]
			if e.SoundMissing {
				sound += " (file missing)"
				problem("the sound file for %s is missing", e.Status)
			}
			config = append(config, fmt.Sprintf("    %s: %s, %s", e.Status, onOff(e.Enabled), sound))
		}
	}
	// tidy comes first: scrub could mangle a long folder name inside the home path.
	clean := func(s string) string { return scrub(tidy(s, home)) }
	if observersErr != nil {
		text := clean(observersErr.Error())
		problems = append(problems, "- Other agents: "+text)
		engines = append(engines, "", "Other agents", "  Could not be read: "+text)
	}
	for _, o := range observers {
		engines = append(engines, "", agentNames[o.Agent]+" (reports events only)", "  State: "+string(o.State))
		if o.Config != "" {
			engines = append(engines, "  Settings file: "+clean(o.Config))
		}
		if o.Reason != "" {
			engines = append(engines, "  Reason: "+clean(o.Reason))
			problems = append(problems, "- "+agentNames[o.Agent]+": "+clean(o.Reason))
		}
	}
	if len(problems) == 0 {
		problems = []string{"- none found by these checks"}
	}

	build := "development"
	if release == "yes" {
		build = "release"
	}
	webview, _, _ = strings.Cut(webview, "\n")
	lines := []string{"Agent Chime " + version + " diagnostics, " + time.Now().Format(time.RFC3339),
		"Read this before posting it: log lines can name folders and projects.",
		"", "Build: " + build, "System: " + system, "Web view: " + clip(webview), "", "Possible problems"}
	lines = append(lines, problems...)
	lines = append(lines, engines...)
	if len(config) > 0 {
		lines = append(append(lines, "", "Settings"), config...)
	}
	lines = append(lines, "", "Not checked: the system's notification permission and Focus (Do Not Disturb). Send test shows whether a notification arrives.")
	return tidy(strings.Join(lines, "\n"), home)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// engineLog returns when the log was last written and its latest warnings and errors, scrubbed.
func engineLog(path string) (time.Time, []string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, nil, err
	}
	if !info.Mode().IsRegular() { // opening a pipe would block
		return time.Time{}, nil, errors.New("the log is not a file")
	}
	file, err := os.Open(path)
	if err != nil {
		return time.Time{}, nil, err
	}
	defer func() { _ = file.Close() }()
	if _, err := file.Seek(max(0, info.Size()-logRead), io.SeekStart); err != nil {
		return time.Time{}, nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, logRead))
	if err != nil {
		return time.Time{}, nil, err
	}
	var found []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "] [WARN] ") || strings.Contains(line, "] [ERROR] ") {
			found = append(found, clip(scrub(strings.TrimSpace(line))))
		}
	}
	return info.ModTime(), found[max(0, len(found)-logKept):], nil
}

func clip(s string) string {
	if r := []rune(s); len(r) > lineKept {
		return string(r[:lineKept]) + "…"
	}
	return s
}

// secrets are masked in text the app did not write: log lines and errors. Order matters.
var secrets = []struct {
	find *regexp.Regexp
	with string
}{
	// net/url quotes the address it was given, scheme or not, with %q: a quote or space inside it is escaped, not an end.
	{regexp.MustCompile(`\b(Get|Post|Put|Patch|Head|Delete|parse) "(?:\\.|[^"\\\n])*"`), `${1} "<url>"`},
	{regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://\S+`), "<url>"}, // webhook URLs carry tokens; up to the next space, so a quote inside one ends nothing
	{regexp.MustCompile(`[\w.+-]+@[\w-]+(\.[\w-]+)+`), "<email>"},
	{regexp.MustCompile(`(?i)((?:token|secret|password|passwd|api[_-]?key|authorization|chat[_-]?id)["']?\s*[:=]\s*["']?(?:bearer |basic )?)[^\s"',}]+`), "${1}<redacted>"},
	{regexp.MustCompile(`-(Users|home)-[^/\\\s"']+`), "-<folder>"}, // agents name transcript folders after project paths
	{regexp.MustCompile(`[A-Za-z0-9_+=-]{32,}`), "<redacted>"},     // keys and session ids
}

func scrub(s string) string {
	for _, secret := range secrets {
		s = secret.find.ReplaceAllString(s, secret.with)
	}
	return s
}

var homeFolders = regexp.MustCompile(`(/Users/|/home/|[A-Za-z]:\\Users\\)[^\\/\n:"']+`)

// tidy writes home folders as "~": the text can end up in a public issue.
func tidy(s, home string) string {
	if len(home) > 1 {
		if real, err := filepath.EvalSymlinks(home); err == nil && real != home {
			s = strings.ReplaceAll(s, real, "~") // first: it can contain home
		}
		s = strings.ReplaceAll(s, home, "~")
	}
	return homeFolders.ReplaceAllString(s, "~")
}
