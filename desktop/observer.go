package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/desktop/settings"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// Observer agents are never installs: they have their own bound methods, and the
// frontend still names the agent only.

// Tests replace these: the OpenCode fixture is a linux engine that never runs.
var goos, goarch, runIO = runtime.GOOS, runtime.GOARCH, engine.RunnerIO(engine.ExecRunnerIO)

// Observers lists the registered observer agents, looked up afresh on every call.
func (a *App) Observers() ([]engine.Observer, error) {
	root := a.controlRoot
	if root == "" {
		var err error
		if root, err = installruntime.ControlRoot(); err != nil {
			return nil, err
		}
	}
	found, err := engine.Observers(context.Background(), goos, goarch, root)
	if err != nil {
		return nil, err
	}
	shared, _ := config.Resolve(config.SnapshotEnv()) // no path matches no file
	for n := range found {
		found[n].SharedFile = sameFile(found[n].Config, shared.Path)
	}
	return found, nil
}

func sameFile(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

// observer discovers agent again and refuses it unless it is managed.
func (a *App) observer(agent string) (engine.Observer, error) {
	found, err := a.Observers()
	if err != nil {
		return engine.Observer{}, err
	}
	for _, o := range found {
		if o.Agent != agent {
			continue
		}
		if o.State != engine.ObserverManaged {
			return engine.Observer{}, errors.New(o.Reason)
		}
		return o, nil
	}
	return engine.Observer{}, fmt.Errorf("unsupported agent %q", agent)
}

// LoadCues returns the switches of a managed observer agent.
func (a *App) LoadCues(agent string) (settings.CueView, error) {
	o, err := a.observer(agent)
	if err != nil {
		return settings.CueView{}, err
	}
	switch agent {
	case "cursor":
		return settings.LoadCursor(cursorSource(o))
	case "gemini", "antigravity":
		return settings.LoadGemini(agent, o.RuntimeRoot)
	case "opencode":
		return settings.LoadOpenCode(context.Background(), openCodeSource(o), openCodeEngine(o))
	}
	return settings.CueView{}, fmt.Errorf("unsupported agent %q", agent)
}

// SaveCues applies changes to the settings of a managed observer agent read at revision.
func (a *App) SaveCues(agent, revision string, changes []settings.CueChange) (settings.CueView, error) {
	// Discovery holds no lease, so the engine to run is verified again right here.
	o, err := a.observer(agent)
	if err != nil {
		return settings.CueView{}, err
	}
	switch agent {
	case "cursor":
		return settings.SaveCursor(cursorSource(o), revision, changes)
	case "gemini", "antigravity":
		return settings.SaveGemini(agent, o.RuntimeRoot, revision, changes)
	case "opencode":
		return settings.SaveOpenCode(context.Background(), openCodeSource(o), openCodeEngine(o), revision, changes)
	}
	return settings.CueView{}, fmt.Errorf("unsupported agent %q", agent)
}

func cursorSource(o engine.Observer) settings.CursorSource {
	return settings.CursorSource{Config: o.Config, RuntimeRoot: o.RuntimeRoot}
}

func openCodeSource(o engine.Observer) settings.OpenCodeSource {
	return settings.OpenCodeSource{ControlRoot: o.ControlRoot, Config: o.Config, RuntimeRoot: o.RuntimeRoot}
}

func openCodeEngine(o engine.Observer) settings.Engine {
	return func(ctx context.Context, stdin []byte, args ...string) (string, string, error) {
		return o.Run(ctx, runIO, stdin, args...)
	}
}
