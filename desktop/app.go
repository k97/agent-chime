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

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/desktop/setup"
	"github.com/777genius/agent-notifications/internal/codexsetup"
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
	installs    []engine.Install    // nil until the first Installs call returns
	updates     bool                // set before the app runs: this build can update itself
	sessions    *sessionquiet.Store // nil means the user's own, see store
	controlRoot string              // "" means installruntime.ControlRoot()
	run         engine.Runner       // nil means engine.ExecRunner; tests never run an engine
	setupMu     sync.Mutex          // one setup or remove at a time; never a.mu, which Installs takes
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

// ChooseSoundFile returns "" when the dialog is cancelled.
func (a *App) ChooseSoundFile() (string, error) {
	path, err := a.app.Dialog.OpenFile().AddFilter("Sounds", "*.mp3;*.wav;*.flac;*.ogg;*.aiff").PromptForSingleSelection()
	if err != nil && err.Error() == "cancelled by user" { // how Windows reports cancel
		return "", nil
	}
	return path, err
}

func (a *App) OpenOSSettings() error {
	name, args := osSettingsCommand(runtime.GOOS)
	if name == "" {
		return errors.New("no notification settings to open on this system")
	}
	return exec.Command(name, args...).Run()
}

// Actions says what Preferences offers for an agent's setup. SetUp is "setup",
// "update", "repair" or "" with Reason saying why not. Folder is the agent's
// folder in use: an app opened from Finder does not see a CODEX_HOME set only
// in a shell. Notice is shown beside the button before Set up runs.
type Actions struct {
	SetUp                  string
	Remove                 bool
	Reason, Folder, Notice string
}

const noBundle = "This copy of Agent Chime has no engine inside. Download it again."

// SetupResult is what a setup or remove did, in plain words.
type SetupResult struct {
	Message, NextStep string
	Warnings          []string
}

// Actions reads files only: it runs no engine.
func (a *App) Actions(agent string) (Actions, error) {
	if agent != "codex" {
		return Actions{}, fmt.Errorf("setting up %q is not supported yet", agent)
	}
	home, _ := os.UserHomeDir()
	dir := engine.AgentDir("codex", home, os.Getenv)
	act := Actions{Folder: dir, Remove: codexsetup.HasManagedHooks(dir)}
	installed, bundled := engine.PluginVersion(filepath.Join(dir, codexsetup.InstallDirName)), engine.PluginVersion(bundleDir())
	plugin, _ := engine.PluginEnabled(filepath.Join(dir, "config.toml"))
	switch {
	case plugin:
		act.Reason = "A Codex plugin named claude-notifications-go is enabled. Disable it in Codex first, or you may get every notification twice."
	// Never a downgrade, with or without our hooks: hooks removed outside the app leave the engine.
	case installed != "" && bundled == "":
		act.Reason = noBundle
	case engine.Newer(installed, bundled):
		act.Reason = "A newer engine is installed."
	case !act.Remove:
		act.SetUp = "setup"
	case engine.Newer(bundled, installed):
		act.SetUp = "update"
	default: // also an engine or helper gone missing
		act.SetUp = "repair"
	}
	if act.SetUp != "" {
		act.Notice = helperNotice(a.controlRoot)
	}
	return act, nil
}

// SetUp sets up, updates or repairs the agent's hooks from the bundle inside the app.
func (a *App) SetUp(agent string) (SetupResult, error) {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	act, err := a.Actions(agent) // again: the screen can be stale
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
	r, err := setup.Codex(context.Background(), setup.Env{Bundle: bundle, CodexHome: act.Folder, ControlRoot: a.controlRoot})
	a.Installs()
	if err != nil {
		return SetupResult{}, err
	}
	return setupResult(r), nil
}

func setupResult(r setup.Report) SetupResult {
	warnings := r.Warnings
	if r.SettingsProblem != "" {
		warnings = append(warnings, r.SettingsProblem)
	}
	return SetupResult{Message: "Codex is set up.", NextStep: "In Codex, open /hooks, trust the Agent Chime entries, then start a new session.", Warnings: plainWarnings(warnings)}
}

const (
	helperWarningPrefix = "runtime committed; native registration reconciliation incomplete: "
	helperWarning       = "Another notification helper is registered on this Mac. Clicking a notification may open it instead of Agent Chime."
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

// Remove removes the hooks Agent Chime set up for the agent, keeping the settings file.
func (a *App) Remove(agent string) (SetupResult, error) {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	act, err := a.Actions(agent)
	if err != nil {
		return SetupResult{}, err
	}
	err = setup.RemoveCodex(context.Background(), setup.Env{CodexHome: act.Folder, ControlRoot: a.controlRoot})
	a.Installs()
	if err != nil {
		return SetupResult{}, err
	}
	return SetupResult{Message: "Agent Chime's hooks are removed from Codex."}, nil
}
