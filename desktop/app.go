package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/desktop/setup"
	"github.com/777genius/agent-notifications/internal/codexsetup"
	"github.com/777genius/agent-notifications/internal/desktopinstall"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/777genius/agent-notifications/internal/sounds"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// App holds the methods bound to the frontend. The frontend names an agent
// only ("" for all agents); the engine to run is always chosen here from the
// installs Discover or Observers returned, never from data the frontend sends.
type App struct {
	app         *application.App
	mu          sync.Mutex
	installs    []engine.Install                              // nil until the first Installs call returns
	updates     bool                                          // set before the app runs: this build can update itself
	usage       *usageCounter                                 // set before the app runs, see usage.go
	sessions    *sessionquiet.Store                           // nil means the user's own, see store
	controlRoot string                                        // "" means installruntime.ControlRoot()
	run         engine.Runner                                 // nil means engine.ExecRunner; tests never run an engine
	setupMu     sync.Mutex                                    // one setup or remove at a time; never a.mu, which Installs takes
	goos        string                                        // "" means runtime.GOOS
	exists      func(string) bool                             // nil means an executable file; tests never find the real claude
	confirm     func() bool                                   // nil means ask in a dialog; tests never open one
	start       func(note, name string, args ...string) error // nil means startDetached; tests never run the uninstaller
}

var errNoEngine = errors.New("no engine found: see Preferences")

// Installs looks for the engines again. Probing can take about 20 s, so the
// frontend never waits on it before drawing the window.
func (a *App) Installs() []engine.Install {
	home, _ := os.UserHomeDir()
	found := engine.Discover(runtime.GOOS, home, os.Getenv, a.runner())
	a.mu.Lock()
	a.installs = found
	a.mu.Unlock()
	return found
}

func (a *App) runner() engine.Runner {
	if a.run == nil {
		return engine.ExecRunner
	}
	return a.run
}

// find returns the agent's install, or for all agents ("") the first that wants accepts.
func (a *App) find(agent string, want func(engine.Install) bool) (engine.Install, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.installs == nil {
		return engine.Install{}, errors.New("the engines are still being checked")
	}
	for _, i := range a.installs {
		if agent == "" && want(i) || agent != "" && i.Agent == agent {
			return i, nil
		}
	}
	if agent == "" {
		return engine.Install{}, errNoEngine
	}
	return engine.Install{}, fmt.Errorf("unsupported agent %q", agent)
}

// root is the install folder the settings of agent are validated against, ""
// when it is not on disk: Discover names the Codex folder even with no engine
// there, and bundled sounds resolved against it would all look missing.
func (a *App) root(agent string) (string, error) {
	i, err := a.find(agent, func(i engine.Install) bool { return isDir(i.Root) })
	if errors.Is(err, errNoEngine) || err == nil && !isDir(i.Root) {
		return "", nil
	}
	return i.Root, err
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return path != "" && err == nil && info.IsDir()
}

// screen is where the sound screen of agent works: the install folder its
// settings and sounds are resolved against and, for Pi, its own settings file.
// Pi and Qoder are observer agents, refused unless managed.
func (a *App) screen(agent string) (root, file string, err error) {
	if agent != "pi" && agent != "qoder" {
		root, err = a.root(agent)
		return root, "", err
	}
	o, err := a.observer(agent)
	if err != nil {
		return "", "", err
	}
	if agent == "pi" {
		return o.RuntimeRoot, o.Config, nil
	}
	root, err = a.root("") // Qoder reads the shared file
	return root, "", err
}

func (a *App) Load(agent string) (settings.View, error) {
	root, file, err := a.screen(agent)
	if err != nil {
		return settings.View{}, err
	}
	if agent == "pi" {
		return settings.LoadIn(file, root, agent)
	}
	return settings.Load(root, agent)
}

func (a *App) Save(agent, revision string, changes []settings.Change) (settings.View, error) {
	root, file, err := a.screen(agent)
	if err != nil {
		return settings.View{}, err
	}
	if agent == "pi" {
		return settings.SaveIn(file, root, agent, revision, changes)
	}
	return settings.Save(root, agent, revision, changes)
}

func (a *App) SoundList(agent string) ([]sounds.SoundInfo, error) {
	root, _, err := a.screen(agent)
	found := engine.Sounds(root)
	if agent == "qoder" { // its package ships no packs
		found = slices.DeleteFunc(found, func(s sounds.SoundInfo) bool {
			return strings.HasPrefix(s.Path, "${AGENT_NOTIFICATIONS_ROOT}/sounds/packs/")
		})
	}
	return found, err
}

// Play plays a sound as stored in the settings. All agents, and Pi and Qoder,
// which have no engine here, use the first engine found.
func (a *App) Play(agent, sound string, volume float64) error {
	if agent == "pi" || agent == "qoder" {
		agent = ""
	}
	i, err := a.find(agent, func(i engine.Install) bool { return i.State != engine.Absent })
	if err != nil {
		return err
	}
	return i.Play(context.Background(), a.runner(), sound, volume)
}

// SendTest sends a test notification; all agents use the first ready engine. When
// it cannot run, the engine closest to ready says why.
func (a *App) SendTest(agent, status string) error {
	for _, state := range []engine.State{engine.Ready, engine.NoHelper, engine.Original, engine.NotDownloaded} {
		i, err := a.find(agent, func(i engine.Install) bool { return i.State == state })
		if errors.Is(err, errNoEngine) {
			continue
		}
		if err != nil {
			return err
		}
		return i.SendTest(context.Background(), a.runner(), status)
	}
	return errors.New("No engine found. Send test needs the Agent Chime build: see Preferences.")
}

// SendSetupTest sends one test notification through the record's shared engine,
// the one OpenCode, Gemini CLI and Antigravity run (Claude Code may have its own).
// Without a record, the first ready engine sends it, as Send test does.
func (a *App) SendSetupTest() error {
	l, _, err := installruntime.ReadOwnership(a.controlRoot)
	if err != nil || l.RuntimeRoot == "" {
		return a.SendTest("", "task_complete")
	}
	return engine.Locate("claude", a.os(), l.RuntimeRoot, a.runner()).SendTest(context.Background(), a.runner(), "task_complete")
}

// ChooseSoundFile returns "" when the dialog is cancelled.
func (a *App) ChooseSoundFile() (string, error) {
	path, err := a.app.Dialog.OpenFile().AddFilter("Sounds", "*.mp3;*.wav;*.flac;*.ogg;*.aiff").PromptForSingleSelection()
	if err != nil && err.Error() == "cancelled by user" { // how Windows reports cancel
		return "", nil
	}
	return path, err
}

func (a *App) OpenOSSettings() error {
	name, args := osSettingsCommand(runtime.GOOS, "notifications")
	if name == "" {
		return errors.New("no notification settings to open on this system")
	}
	return runOpen(name, args)
}

// OpenSoundSettings opens System Settings > Sound. The app never changes the alert volume itself.
func (a *App) OpenSoundSettings() error {
	name, args := osSettingsCommand(runtime.GOOS, "sound")
	if name == "" {
		return errors.New("no sound settings to open on this system")
	}
	return runOpen(name, args)
}

// Actions says what Preferences offers for an agent's setup. SetUp is "setup",
// "update", "repair" or "" with Reason saying why not. Folder is the agent's
// folder in use: an app opened from Finder does not see a CODEX_HOME set only
// in a shell; Found says it exists. Notice is shown beside the button before
// Set up runs. Other says the original installation wrote the shared record.
type Actions struct {
	SetUp                  string
	Remove                 bool
	Reason, Folder, Notice string
	Found, Other           bool
}

const (
	noBundle       = "This copy of Agent Chime has no engine inside. Download it again."
	noWindows      = "Setting up agents from the app is not available on Windows yet."
	otherInstall   = "Set up by another installation. Agent Chime leaves it as it is."
	newerInstalled = "A newer engine is installed."
)

// setupAgents names the agents the app sets up, as the user knows them.
var setupAgents = map[string]string{"codex": "Codex", "opencode": "OpenCode", "gemini": "Gemini CLI", "antigravity": "Antigravity", "claude": "Claude Code"}

// consumerIDs are the record's names of the agents the app sets up through the record.
var consumerIDs = map[string]string{"opencode": desktopinstall.OpenCodeConsumerID, "gemini": desktopinstall.GeminiConsumerID, "antigravity": desktopinstall.AntigravityConsumerID, "claude": claudeConsumerID}

// engineSetup is the setup and removal of an agent the bundled engine sets up.
func engineSetup(agent string) (func(context.Context, engine.Runner, setup.Env) (setup.Report, error), func(context.Context, engine.Runner, setup.Env) ([]string, error), error) {
	switch agent {
	case "opencode":
		return setup.OpenCode, setup.RemoveOpenCode, nil
	case "gemini":
		return setup.Gemini, setup.RemoveGemini, nil
	case "antigravity":
		return setup.Antigravity, setup.RemoveAntigravity, nil
	}
	return nil, nil, fmt.Errorf("unsupported agent %q", agent)
}

// SetupResult is what a setup or remove did, in plain words.
type SetupResult struct {
	Message, NextStep string
	Warnings          []string
}

func (a *App) os() string {
	if a.goos == "" {
		return runtime.GOOS
	}
	return a.goos
}

// Actions is actions for the screen: a folder under the home folder shows as ~.
func (a *App) Actions(agent string) (Actions, error) {
	act, err := a.actions(agent)
	home, _ := os.UserHomeDir()
	if rest, ok := strings.CutPrefix(act.Folder, home); home != "" && ok && (rest == "" || os.IsPathSeparator(rest[0])) {
		act.Folder = "~" + rest
	}
	return act, err
}

// actions reads files and asks the recorded engines (probe, --version) only.
func (a *App) actions(agent string) (Actions, error) {
	if _, ok := setupAgents[agent]; !ok {
		return Actions{}, fmt.Errorf("setting up %q is not supported yet", agent)
	}
	home, _ := os.UserHomeDir()
	dir := engine.AgentDir(agent, home, os.Getenv)
	act := Actions{Folder: dir, Found: isDir(dir)}
	if a.os() == "windows" {
		act.Reason = noWindows
		return act, nil
	}
	l, pending, lerr := installruntime.ReadOwnership(a.controlRoot) // unreadable: the engine says why when it runs
	claudeDir := engine.AgentDir("claude", home, os.Getenv)
	ourClaude := engine.OurClaudePlugin(claudeDir) != "" // a setup stopped halfway can be removed too
	if originalHere(l, pending, lerr, home, a.os(), runtime.GOARCH, a.runner()) {
		act.Other, act.Reason = true, otherInstall
		// The one exception: Agent Chime may still remove its own Claude Code setup.
		act.Remove = agent == "claude" && (ourClaude || setup.OurClaudeRoot(l.Consumers[claudeConsumerID].RuntimeRoot, claudeDir))
		return act, nil
	}
	bundle := bundleDir()
	refusal := setup.ClaudeEngineRefusal(l, claudeDir)
	if agent == "codex" {
		codexActions(&act, bundle)
		if act.SetUp != "" && refusal == setup.SetUpFromTerminal { // Claude Code must stay the last to leave Claude's root
			act.SetUp, act.Reason = "", refusal
		}
	} else {
		_, act.Remove = l.Consumers[consumerIDs[agent]]
		act.Remove = act.Remove || agent == "claude" && ourClaude
		switch {
		case engineBinary(bundle, a.os(), runtime.GOARCH) == "":
			act.Remove, act.Reason = false, noBundle // removing runs the bundled engine too
		case agent != "claude" && refusal != "":
			act.Reason = refusal
		case newerRecorded(l, consumerIDs[agent], bundle, a.os(), runtime.GOARCH, a.runner()):
			act.Reason = newerInstalled
		case act.Remove:
			act.SetUp = "repair"
		default:
			act.SetUp = "setup"
		}
	}
	if act.SetUp != "" {
		act.Notice = helperNotice(a.controlRoot)
	}
	return act, nil
}

func codexActions(act *Actions, bundle string) {
	act.Remove = codexsetup.HasManagedHooks(act.Folder)
	installed, bundled := engine.PluginVersion(filepath.Join(act.Folder, codexsetup.InstallDirName)), engine.PluginVersion(bundle)
	switch { // an enabled Codex plugin is the original's: originalHere decided before
	// Never a downgrade, with or without our hooks: hooks removed outside the app leave the engine.
	case bundled == "":
		act.Reason = noBundle
	case engine.Newer(installed, bundled): // fails open on purpose for an unreadable version; "-alpha.N" suffixes compare equal
		act.Reason = newerInstalled
	case !act.Remove:
		act.SetUp = "setup"
	case engine.Newer(bundled, installed):
		act.SetUp = "update"
	default: // also an engine or helper gone missing
		act.SetUp = "repair"
	}
}

// SetUp sets up, updates or repairs the agent from the bundle inside the app.
func (a *App) SetUp(agent string) (SetupResult, error) {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	act, err := a.actions(agent) // again: the screen can be stale
	if err != nil {
		return SetupResult{}, err
	}
	if act.SetUp == "" {
		return SetupResult{}, errors.New(act.Reason)
	}
	bundle := bundleDir()
	if bundle == "" {
		return SetupResult{}, errors.New(noBundle)
	}
	var r setup.Report
	switch agent {
	case "codex":
		r, err = setup.Codex(context.Background(), a.runner(), setup.Env{Bundle: bundle, CodexHome: act.Folder, ControlRoot: a.controlRoot, Engine: engineBinary(bundle, a.os(), runtime.GOARCH)})
	case "claude":
		var e setup.ClaudeEnv
		if e, err = a.claudeEnv(bundle); err == nil {
			r, err = setup.Claude(context.Background(), a.claudeRunner(e.Home), e)
		}
		err = plainError(err)
	default:
		l, _, lerr := installruntime.ReadOwnership(a.controlRoot)
		e := setup.Env{Bundle: bundle, ControlRoot: a.controlRoot, Engine: engineBinary(bundle, a.os(), runtime.GOARCH), FirstRuntime: lerr == nil && l.RuntimeRoot == ""}
		var install func(context.Context, engine.Runner, setup.Env) (setup.Report, error)
		if install, _, err = engineSetup(agent); err != nil {
			return SetupResult{}, err
		}
		r, err = install(context.Background(), a.runner(), e)
		err = plainError(err)
	}
	a.Installs()
	if err != nil {
		return SetupResult{}, err
	}
	return setupResult(agent, r), nil
}

// claudeEnv names what Claude Code's setup works with, finding claude now:
// never on a refresh.
func (a *App) claudeEnv(bundle string) (setup.ClaudeEnv, error) {
	home, _ := os.UserHomeDir()
	exists := a.exists
	if exists == nil {
		exists = isExecutable
	}
	claude, err := setup.FindClaude(a.runner(), home, exists)
	return setup.ClaudeEnv{Claude: claude, ClaudeDir: engine.AgentDir("claude", home, os.Getenv), Bundle: bundle,
		Engine: engineBinary(bundle, a.os(), runtime.GOARCH), ControlRoot: a.controlRoot, Home: home}, err
}

// claudeRunner runs claude, and what it runs, from the home folder: never in
// a project's .claude folder.
func (a *App) claudeRunner(home string) engine.Runner {
	if a.run != nil {
		return a.run
	}
	return engine.RunIn(home)
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0
}

// removeClaude is refused while OpenCode or Gemini CLI run from Claude Code's
// plugin folder: Claude deletes it. Set up from Terminal, Claude Code goes
// last: only then does the engine forget its folder as the record's root.
// With Claude Code's command gone and our plugin no longer listed, only the
// engine's own entry is removed.
func (a *App) removeClaude() (string, error) {
	e, err := a.claudeEnv(bundleDir())
	l, _, _ := installruntime.ReadOwnership(a.controlRoot)
	switch setup.ClaudeEngineRefusal(l, e.ClaudeDir) {
	case setup.SharedEngine:
		return "", errors.New(setup.SharedEngine)
	case setup.SetUpFromTerminal:
		for id := range l.Consumers {
			if id != setup.ClaudeConsumerID && id != setup.PreparationConsumerID {
				return "", errors.New(setup.RemoveOthersFirst)
			}
		}
	}
	note := ""
	if errors.Is(err, setup.ErrClaudeNotFound) {
		if engine.OurClaudePlugin(e.ClaudeDir) != "" {
			return "", errors.New("Claude Code's command was not found. Open Claude Code once from Terminal, then press Remove again.")
		}
		err, note = nil, " Claude Code's plugin was not found."
	}
	if err == nil {
		err = setup.RemoveClaude(context.Background(), a.claudeRunner(e.Home), e)
	}
	return note, plainError(err)
}

// plainError shows an engine failure without a home folder.
func plainError(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(plainWarnings([]string{err.Error()})[0])
}

func setupResult(agent string, r setup.Report) SetupResult {
	warnings := r.Warnings
	if r.SettingsProblem != "" {
		warnings = append(warnings, r.SettingsProblem)
	}
	next := "Restart " + setupAgents[agent] + "."
	switch agent {
	case "codex":
		next = "Start Codex and trust Agent Chime's hooks when it asks."
	case "claude":
		next = "Start a new Claude Code session."
	}
	return SetupResult{Message: setupAgents[agent] + " is set up.", NextStep: next, Warnings: plainWarnings(warnings)}
}

const (
	helperWarningPrefix = "runtime committed; native registration reconciliation incomplete: "
	helperWarning       = "Another copy of Agent Chime's helper is registered, so a click may open that copy."
)

// The one engine failure that means another helper is registered, as
// native_registration.go words it (the path is quoted with %q). The same
// prefix also carries other failures, and errors.Join puts several on lines.
var callbackReader = regexp.MustCompile(`LaunchServices still prefers a different callback reader "(?:[^"\\]|\\.)*"; explicitly reconcile that registration`)

// A home folder at a word start, so /opt/home/x/ is left alone. A name may hold
// one space ("First Last") when a separator follows. The separator is optional
// at the end of the path; Windows ones may be doubled (the engine quotes paths
// with %q), forward or back, and the drive and Users are any case.
var (
	unixHome = regexp.MustCompile(`(^|[\s"'(=])(?:file://)?/(?:Users|home)/(?:[^/\s"'),;:]+ [^/\s"'),;:]+(/)|[^/\s"'),;:]+(/?))`)
	winHome  = regexp.MustCompile(`(?i)(^|[\s"'(=])[a-z]:[\\/]+users[\\/]+(?:[^\\/\s"'),;:]+ [^\\/\s"'),;:]+([\\/]+)|[^\\/\s"'),;:]+([\\/]*))`)
)

// plainWarnings puts the engine's warnings in words for a person. The
// callback-reader failure becomes one plain sentence (its path is dropped) and
// the rest of that warning is kept, so no other failure is hidden. A home
// folder anywhere shows as ~. The input is not changed.
func plainWarnings(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	for i, w := range in {
		if callbackReader.MatchString(w) {
			w = strings.TrimPrefix(callbackReader.ReplaceAllLiteralString(w, helperWarning), helperWarningPrefix)
		}
		w = unixHome.ReplaceAllString(w, "${1}~${2}${3}")
		out[i] = winHome.ReplaceAllString(w, "${1}~${2}${3}")
	}
	return out
}

// Remove removes what Agent Chime set up for the agent, keeping the settings file.
func (a *App) Remove(agent string) (SetupResult, error) {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	act, err := a.actions(agent)
	if err != nil {
		return SetupResult{}, err
	}
	if !act.Remove {
		if act.Reason != "" {
			return SetupResult{}, errors.New(act.Reason)
		}
		return SetupResult{}, fmt.Errorf("%s is not set up by Agent Chime.", setupAgents[agent])
	}
	// The root is read before the removal, which may delete the install folder.
	// OpenCode's cues are cleared first: the engine edits them only while the agent is set up.
	root, _ := a.root(agent)
	var forgetErr error
	if agent == "opencode" && !act.Other {
		forgetErr = a.forgetOpenCode()
	}
	note := ""
	var warnings []string
	switch agent {
	case "codex":
		err = setup.RemoveCodex(context.Background(), setup.Env{CodexHome: act.Folder, ControlRoot: a.controlRoot})
	case "claude":
		note, err = a.removeClaude()
	default:
		e := setup.Env{ControlRoot: a.controlRoot, Engine: engineBinary(bundleDir(), a.os(), runtime.GOARCH)}
		var remove func(context.Context, engine.Runner, setup.Env) ([]string, error)
		if _, remove, err = engineSetup(agent); err == nil {
			warnings, err = remove(context.Background(), a.runner(), e)
			err = plainError(err)
		}
	}
	a.Installs()
	if err != nil {
		return SetupResult{}, err
	}
	// Shared with the original's Claude plugin when it wrote the record: leave them.
	if !act.Other {
		if agent != "opencode" {
			forgetErr = settings.Forget(root, agent)
		}
		_, sessionsErr := a.store().ForgetProvider(agent)
		if forgetErr != nil && sessionsErr != nil {
			forgetErr = fmt.Errorf("%s; %s", strings.TrimSuffix(forgetErr.Error(), "."), sessionsErr)
		} else if sessionsErr != nil {
			forgetErr = sessionsErr
		}
	}
	message := "Agent Chime's setup is removed from " + setupAgents[agent] + "." + note
	if agent == "codex" {
		message = "Agent Chime's hooks are removed from Codex."
	}
	if forgetErr != nil {
		message += " Its sound choices could not be cleared: " + strings.TrimSuffix(plainError(forgetErr).Error(), ".") + "."
	}
	return SetupResult{Message: message, Warnings: plainWarnings(warnings)}, nil
}

// forgetOpenCode clears OpenCode's managed cues. Without a managed OpenCode there is nothing to clear.
func (a *App) forgetOpenCode() error {
	o, err := a.observer("opencode")
	if err != nil {
		return nil
	}
	return settings.ForgetOpenCode(context.Background(), openCodeSource(o), openCodeEngine(o))
}

// runOpen runs a command that opens a settings pane. `open` returns at once; the deadline only stops a hung one.
func runOpen(name string, args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Run()
}
