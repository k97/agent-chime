// Package engine finds the installed notification engine of each agent and runs it.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/777genius/agent-notifications/internal/codexsetup"
	"github.com/777genius/agent-notifications/internal/sounds"
)

// State says what is installed for an agent.
type State string

const (
	Ready    State = "ready"     // an engine that answers the Agent Chime probe
	NoHelper State = "no-helper" // a ready engine without bin/ClaudeNotifier.app, which macOS needs to send
	Original State = "original"  // an engine without the probe, such as an older one
	// A native Codex plugin installed without its engine binary.
	NotDownloaded State = "not-downloaded"
	Absent        State = "absent" // no engine binary found
)

// cannotSend says, for each state but Ready, why Send test cannot run.
var cannotSend = map[State]string{
	NoHelper:      "Send test needs the notification helper, which isn't installed yet.",
	Original:      "Send test needs the Agent Chime build. This agent runs an older engine.",
	Absent:        "Send test needs the engine, which isn't installed.",
	NotDownloaded: "Send test needs the engine, and the Codex plugin is installed without it.",
}

const (
	pluginName = "claude-notifications-go"
	ourPlugin  = pluginName + "@agent-chime" // Claude Code's key for Agent Chime's plugin; any other marketplace's is the original's
	ProbeReply = "agent-chime-engine 1"      // what Agent Chime's engine prints for test-notification --probe
	runTimeout = 10 * time.Second
)

// Install is the engine of one agent. Root and Binary are empty when no
// absolute install location is known.
type Install struct {
	Agent, Root, Binary string
	State               State
	goos                string
}

// Runner runs an engine binary and returns its combined output and the process
// error unchanged. env entries are added to the process environment.
type Runner func(ctx context.Context, bin string, env []string, args ...string) (string, error)

// ExecRunner is the real Runner. It never goes through a shell.
var ExecRunner = RunIn("")

// RunIn is the real Runner, run in dir ("" for the app's own working folder)
// with stdin closed.
func RunIn(dir string) Runner {
	return func(ctx context.Context, bin string, env []string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...) // exec keeps the last value of a repeated key
		cmd.WaitDelay = time.Second            // a grandchild holding the pipes must not outlast ctx
		hideConsole(cmd)
		out, err := cmd.CombinedOutput()
		if errors.Is(err, exec.ErrWaitDelay) {
			err = nil // reported only when the engine itself exited successfully
		}
		return string(out), err
	}
}

// Discover reports the claude and codex installs, in that order. Codex uses the
// engine set up in CODEX_HOME/claude-notifications-go while its binary is there,
// and otherwise the newest version of the native Codex plugin, if any.
func Discover(goos, home string, getenv func(string) string, run Runner) []Install {
	claude, codexHome := locate("claude", goos, claudeRoot(home, getenv), run), AgentDir("codex", home, getenv)
	codex := locate("codex", goos, filepath.Join(codexHome, pluginName), run)
	if plugin := newestPlugin(codexHome); codex.State == Absent && plugin != "" {
		if codex = locate("codex", goos, plugin, run); codex.State == Absent {
			codex.State = NotDownloaded
		}
	}
	return []Install{claude, codex}
}

// newestPlugin is the newest version folder of the native Codex plugin, or "".
// shortcut: only the plugin's own marketplace is looked at; look at others if it is ever published elsewhere.
func newestPlugin(codexHome string) string {
	dir := filepath.Join(codexHome, "plugins", "cache", pluginName, pluginName)
	entries, _ := os.ReadDir(dir)
	best, bestVersion := "", []int(nil)
	for _, e := range entries {
		v := versionOf(e.Name())
		if v == nil || slices.Compare(v, bestVersion) <= 0 {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), ".codex-plugin", "plugin.json")); err == nil {
			best, bestVersion = filepath.Join(dir, e.Name()), v
		}
	}
	return best
}

// versionOf reads "1.51.6" (and the numbers before any "-suffix") as numbers; nil if it is no version.
func versionOf(name string) []int {
	name, _, _ = strings.Cut(name, "-")
	var v []int
	for _, part := range strings.Split(name, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil
		}
		v = append(v, n)
	}
	return v
}

// PluginVersion is "version" in root/.claude-plugin/plugin.json, "" if unreadable.
func PluginVersion(root string) string {
	data, err := os.ReadFile(filepath.Join(root, ".claude-plugin", "plugin.json"))
	var plugin struct{ Version string }
	if err != nil || json.Unmarshal(data, &plugin) != nil {
		return ""
	}
	return plugin.Version
}

// Newer reports whether bundled is a later major.minor.patch than installed;
// false if either is unreadable.
func Newer(bundled, installed string) bool {
	b, i := versionOf(bundled), versionOf(installed)
	return len(b) == 3 && len(i) == 3 && slices.Compare(b, i) > 0
}

// AgentDir is the folder an agent keeps its own configuration in, as the
// engine resolves it.
func AgentDir(agent, home string, getenv func(string) string) string {
	switch agent {
	case "opencode":
		if dir := strings.TrimSpace(getenv("OPENCODE_CONFIG_DIR")); dir != "" {
			return dir
		}
		if dir := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); dir != "" {
			return filepath.Join(dir, "opencode")
		}
		return filepath.Join(home, ".config", "opencode")
	case "gemini": // GEMINI_CLI_HOME is the folder .gemini is in
		if dir := strings.TrimSpace(getenv("GEMINI_CLI_HOME")); dir != "" {
			home = dir
		}
		return filepath.Join(home, ".gemini")
	case "antigravity": // agy's own state; ~/.gemini/config holds only the shared hook file
		return filepath.Join(home, ".gemini", "antigravity-cli")
	}
	variable := map[string]string{"claude": "CLAUDE_CONFIG_DIR", "codex": "CODEX_HOME"}[agent]
	if dir := getenv(variable); dir != "" {
		return dir
	}
	return filepath.Join(home, "."+agent)
}

// Registration reports whether the agent is set up to call the engine, and says how it knows.
func Registration(agent, home string, getenv func(string) string) (bool, string) {
	dir := AgentDir(agent, home, getenv)
	if agent == "codex" {
		if codexsetup.HasManagedHooks(dir) {
			return true, "registered in hooks.json"
		}
		if enabled, listed := PluginEnabled(filepath.Join(dir, "config.toml")); listed {
			if enabled {
				return true, "plugin enabled in config.toml"
			}
			return false, "plugin disabled in config.toml"
		}
		return false, "no engine hooks in hooks.json"
	}
	return ClaudeRegistration(dir)
}

// ClaudeRegistration reports whether Claude Code, keeping its configuration
// in dir, has Agent Chime's plugin enabled, and says how it knows.
func ClaudeRegistration(dir string) (bool, string) {
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if errors.Is(err, os.ErrNotExist) {
		data, err = []byte("{}"), nil
	}
	var settings struct{ EnabledPlugins map[string]any }
	if err != nil || json.Unmarshal(data, &settings) != nil {
		return false, "the user settings could not be read"
	}
	switch settings.EnabledPlugins[ourPlugin] {
	case true:
		return true, "plugin enabled in the user settings"
	case false:
		return false, "plugin disabled in the user settings"
	}
	for id, on := range settings.EnabledPlugins {
		if strings.HasPrefix(id, pluginName+"@") && on == true {
			return false, "the original's plugin is installed, not Agent Chime's"
		}
	}
	return false, "plugin not listed in the user settings"
}

// PluginEnabled reads enabled from the [plugins."claude-notifications-go@claude-notifications-go"]
// table of Codex's config.toml; listed says the table is there.
// shortcut: reads only that table header form and a plain "enabled = true|false" line in it, the
// form Codex writes; use a TOML parser if this module ever depends on one.
func PluginEnabled(path string) (enabled, listed bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, false
	}
	id := pluginName + "@" + pluginName
	in := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			key := strings.Join(strings.Fields(strings.Trim(strings.TrimSpace(strings.SplitN(line, "#", 2)[0]), "[]")), "")
			in = key == `plugins."`+id+`"` || key == `plugins.'`+id+`'`
			listed = listed || in
			continue
		}
		if k, v, ok := strings.Cut(line, "="); in && ok && strings.TrimSpace(k) == "enabled" {
			v, _, _ = strings.Cut(v, "#")
			enabled = strings.TrimSpace(v) == "true"
		}
	}
	return enabled, listed
}

// Version asks the engine for its version line.
func (i Install) Version(ctx context.Context, run Runner) (string, error) {
	out, err := i.invoke(ctx, run, "version")
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return line, err
}

type pluginEntry struct{ Scope, InstallPath string }

// claudePlugins reads the plugin registry of Claude Code, keeping its
// configuration in dir; nil when it cannot be read.
func claudePlugins(dir string) map[string][]pluginEntry {
	data, err := os.ReadFile(filepath.Join(dir, "plugins", "installed_plugins.json"))
	if err != nil {
		return nil
	}
	var registry struct{ Plugins map[string][]pluginEntry }
	if json.Unmarshal(data, &registry) != nil {
		return nil
	}
	return registry.Plugins
}

// ClaudePluginInstalled reports whether Claude Code's registry lists the
// engine's plugin from a marketplace other than Agent Chime's: that plugin is
// the original's. A registry that cannot be read lists none.
func ClaudePluginInstalled(home string, getenv func(string) string) bool {
	for id, entries := range claudePlugins(AgentDir("claude", home, getenv)) {
		if strings.HasPrefix(id, pluginName+"@") && id != ourPlugin && len(entries) > 0 {
			return true
		}
	}
	return false
}

// claudeRoot returns "" when Claude Code's registry does not name an install of our plugin.
func claudeRoot(home string, getenv func(string) string) string {
	if root := getenv("AGENT_CHIME_CLAUDE_ROOT"); root != "" {
		return root
	}
	return OurClaudePlugin(AgentDir("claude", home, getenv))
}

// OurClaudePlugin is the folder Claude Code, keeping its configuration in dir,
// installed Agent Chime's plugin in, user scope first; "" when it lists none.
func OurClaudePlugin(dir string) string {
	entries := claudePlugins(dir)[ourPlugin]
	if len(entries) == 0 {
		return ""
	}
	for _, entry := range entries {
		if entry.Scope == "user" {
			return entry.InstallPath
		}
	}
	return entries[0].InstallPath
}

// Locate is the engine in root, probed as Discover probes it, with agent's settings.
func Locate(agent, goos, root string, run Runner) Install { return locate(agent, goos, root, run) }

func locate(agent, goos, root string, run Runner) Install {
	i := Install{Agent: agent, State: Absent, goos: goos}
	// A relative root would run a binary found from the working directory.
	if !filepath.IsAbs(root) {
		return i
	}
	name := "claude-notifications"
	if goos == "windows" {
		name += "-windows-amd64.exe"
	}
	i.Root, i.Binary = root, filepath.Join(root, "bin", name)
	if info, err := os.Stat(i.Binary); err != nil || info.IsDir() {
		return i
	}
	i.State = Original
	if out, err := i.invoke(context.Background(), run, "test-notification", "--probe"); err == nil && strings.TrimSpace(out) == ProbeReply {
		i.State = Ready
		if !i.hasHelper() {
			i.State = NoHelper
		}
	}
	return i
}

// hasHelper reports whether the engine can show a notification: on macOS it needs its helper app.
func (i Install) hasHelper() bool {
	if i.goos != "darwin" {
		return true
	}
	_, err := os.Stat(filepath.Join(i.Root, "bin", "ClaudeNotifier.app"))
	return err == nil
}

// invoke runs the engine with its plugin root and a time limit.
func (i Install) invoke(ctx context.Context, run Runner, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	out, err := run(ctx, i.Binary, []string{"CLAUDE_PLUGIN_ROOT=" + i.Root, "AGENT_NOTIFICATIONS_ROOT=" + i.Root}, args...)
	if err != nil && ctx.Err() != nil {
		err = fmt.Errorf("engine did not finish: %w: %w", ctx.Err(), err)
	}
	return out, err
}

// Play plays a sound, given as stored in the settings, through the engine.
// The volume is clamped to 0..1.
func (i Install) Play(ctx context.Context, run Runner, sound string, volume float64) error {
	if i.State == Absent {
		return errors.New("Play needs the engine, which isn't installed.")
	}
	if i.State == NotDownloaded {
		return errors.New("Play needs the engine, and the Codex plugin is installed without it.")
	}
	if strings.TrimSpace(sound) == "" { // Clean would turn it into "."
		return errors.New("No sound is chosen.")
	}
	path := filepath.Clean(strings.NewReplacer("${CLAUDE_PLUGIN_ROOT}", i.Root, "${AGENT_NOTIFICATIONS_ROOT}", i.Root).Replace(sound))
	if !(volume >= 0) { // also NaN
		volume = 0
	}
	volume = min(volume, 1)
	if out, err := i.invoke(ctx, run, "play-sound", path, "--volume", fmt.Sprintf("%.2f", volume)); err != nil {
		return failed("The sound could not be played.", out, err)
	}
	return nil
}

// SendTest sends a test notification for a status. It needs a ready engine.
func (i Install) SendTest(ctx context.Context, run Runner, status string) error {
	if i.State == Ready && !i.hasHelper() { // removed since the engines were checked
		i.State = NoHelper
	}
	if i.State != Ready {
		return errors.New(cannotSend[i.State])
	}
	out, err := i.invoke(ctx, run, "test-notification", "--agent", i.Agent, "--status", status)
	if err == nil {
		return nil
	}
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && exit.ExitCode() == 3 {
		return errors.New("desktop notifications are off")
	}
	return failed("The test notification could not be sent.", out, err)
}

// plainError shows plain words to the user and keeps the cause for errors.Is and errors.As.
type plainError struct {
	msg string
	err error
}

func (e plainError) Error() string { return e.msg }
func (e plainError) Unwrap() error { return e.err }

// failed explains a failed engine run in plain words only. The engine's own first line
// of output goes into the cause, for logs and tests, never into the message shown.
func failed(what, out string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		what += " The engine did not answer in time."
	}
	if line, _, _ := strings.Cut(strings.TrimSpace(out), "\n"); line != "" {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(line))
	}
	return plainError{what, err}
}

// bundled is the stored form of root/sounds.
const bundled = "${AGENT_NOTIFICATIONS_ROOT}/sounds/"

// playable lists the sound formats the engine can play.
var playable = []string{"mp3", "wav", "flac", "ogg", "aiff", "aif"}

// Sounds lists the sounds bundled in root, including its packs, and the system
// sounds. Bundled paths use the root placeholder, so a stored choice survives an
// engine update.
func Sounds(root string) []sounds.SoundInfo {
	// Without root/sounds, sounds.Discover would fall back to other bundles.
	info, err := os.Stat(filepath.Join(root, "sounds"))
	hasBundle := root != "" && err == nil && info.IsDir()
	found := sounds.Discover(sounds.DiscoverOptions{
		PluginRoot:     root,
		IncludeBuiltIn: hasBundle,
		IncludeSystem:  true,
	})
	for n, s := range found {
		if s.Source == "builtin" {
			found[n].Path = bundled + filepath.Base(s.Path)
		}
	}
	if hasBundle {
		found = append(found, packSounds(filepath.Join(root, "sounds", "packs"))...)
	}
	return found
}

// packSounds lists dir/<pack>/<file> as bundled sounds named after their pack.
// Only files the engine can play count, which leaves out licences and notes.
// A pack that cannot be read is left out.
func packSounds(dir string) []sounds.SoundInfo {
	var found []sounds.SoundInfo
	packs, _ := os.ReadDir(dir) // sorted by name; absent in older engines
	for _, pack := range packs {
		if !pack.IsDir() || !offerable(pack.Name()) {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(dir, pack.Name()))
		for _, file := range files {
			name, ext := file.Name(), filepath.Ext(file.Name())
			format := strings.ToLower(strings.TrimPrefix(ext, "."))
			if !file.Type().IsRegular() || !offerable(name) || !slices.Contains(playable, format) {
				continue
			}
			found = append(found, sounds.SoundInfo{
				Name:   strings.TrimSuffix(name, ext) + " (" + pack.Name() + ")",
				Path:   bundled + "packs/" + pack.Name() + "/" + name,
				Format: format,
				Source: "builtin",
			})
		}
	}
	return found
}

// offerable rejects hidden names, and names with "$": the engine expands stored
// paths, so such a path would name a different file.
func offerable(name string) bool {
	return !strings.HasPrefix(name, ".") && !strings.Contains(name, "$")
}
