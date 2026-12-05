package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/settings"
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
}

var errNoEngine = errors.New("no engine found: see Preferences")

// Installs looks for the engines again. Probing can take about 20 s, so the
// frontend never waits on it before drawing the window.
func (a *App) Installs() []engine.Install {
	home, _ := os.UserHomeDir()
	found := engine.Discover(runtime.GOOS, home, os.Getenv, engine.ExecRunner)
	a.mu.Lock()
	a.installs = found
	a.mu.Unlock()
	return found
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
	return i.Play(context.Background(), engine.ExecRunner, sound, volume)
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
		return i.SendTest(context.Background(), engine.ExecRunner, status)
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
