package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/internal/codexsetup"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// uninstallRemoveOrder puts Claude Code last: it keeps the shared engine until the others are gone.
var uninstallRemoveOrder = []string{"codex", "opencode", "gemini", "antigravity", "claude"}

// uninstallScript is the uninstaller inside the app, <app>/Contents/Resources/uninstall.sh,
// or "" if missing. AGENT_CHIME_UNINSTALL_SCRIPT overrides it outside release builds.
func uninstallScript() string {
	path := os.Getenv("AGENT_CHIME_UNINSTALL_SCRIPT")
	if path == "" || release == "yes" {
		exe, err := os.Executable()
		if err != nil {
			return ""
		}
		path = filepath.Join(filepath.Dir(filepath.Dir(exe)), "Resources", "uninstall.sh")
	}
	if info, err := os.Stat(path); !filepath.IsAbs(path) || err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}

// CanUninstall says whether Preferences offers Uninstall: macOS, with the script in the app.
func (a *App) CanUninstall() bool {
	return a.os() != "windows" && uninstallScript() != ""
}

// confirmUninstall asks, with the buttons Uninstall and Cancel.
func (a *App) confirmUninstall() bool {
	return a.ask("Uninstall Agent Chime?", "This removes Agent Chime from every agent, forgets its settings and moves the app to the Trash.", "Uninstall")
}

// ask shows a question with the buttons yes and Cancel, Cancel the default.
func (a *App) ask(title, message, yes string) bool {
	if a.confirm != nil {
		return a.confirm()
	}
	// Show only queues the modal; the buttons answer later. Both send, so a closed dialog cannot hang this.
	answer := make(chan bool, 2)
	d := a.app.Dialog.Question().SetTitle(title).SetMessage(message)
	d.AddButton(yes).OnClick(func() { answer <- true })
	no := d.AddButton("Cancel")
	no.OnClick(func() { answer <- false })
	d.SetDefaultButton(no).SetCancelButton(no)
	d.Show()
	return <-answer
}

// Uninstall removes Agent Chime from every agent, then hands the rest to
// uninstall.sh, which waits for this process to exit and moves the app to the Trash.
func (a *App) Uninstall() error {
	script := uninstallScript()
	if a.os() == "windows" || script == "" {
		return errors.New("This build has no uninstaller.")
	}
	if !a.confirmUninstall() {
		return nil
	}
	// Read before the Removes: they can drop the last Agent Chime entry that shows the original is here.
	home, _ := os.UserHomeDir()
	l, pending, lerr := installruntime.ReadOwnership(a.controlRoot)
	original := originalHere(l, pending, lerr, home, a.os(), runtime.GOARCH, a.runner())
	// Also before: the last Remove deletes plugin.json, which says the Codex copy is ours, so the script cannot tell.
	codexCopy := filepath.Join(engine.AgentDir("codex", home, os.Getenv), codexsetup.InstallDirName)
	codexOurs := !original && ourCodexCopy(codexCopy)
	var errs []error
	for _, agent := range uninstallRemoveOrder {
		if act, err := a.actions(agent); err == nil && act.Remove {
			if _, err := a.Remove(agent); err != nil {
				errs = append(errs, err)
			}
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{script, "--yes", "--wait-pid", strconv.Itoa(os.Getpid()), "--app", filepath.Dir(filepath.Dir(filepath.Dir(exe)))}
	if env, err := a.claudeEnv(bundleDir()); err == nil && env.Claude != "" {
		args = append(args, "--claude", env.Claude)
	}
	if original {
		args = append(args, "--original")
	}
	if codexOurs && codexSkeleton(codexCopy) {
		args = append(args, "--codex-copy-ours")
	}
	start := a.start
	if start == nil {
		start = startDetached
	}
	note := ""
	if len(errs) > 0 { // the app is about to quit: the log is where they can be read
		note = "Remove errors: " + strings.ReplaceAll(errors.Join(errs...).Error(), "\n", "; ")
	}
	if err := start(note, "/bin/bash", args...); err != nil {
		return err
	}
	if a.app != nil {
		a.app.Quit()
	}
	return nil
}

// ourCodexCopy says the Codex copy is Agent Chime's, by the homepage uninstall.sh also looks for.
func ourCodexCopy(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, ".claude-plugin", "plugin.json"))
	return err == nil && bytes.Contains(b, []byte(`"homepage": "https://github.com/k97/agent-chime"`))
}

var errNotSkeleton = errors.New("not only what the Removes leave")

// codexSkeleton says the copy holds only folders, at most a config/config.json that is
// a template some release shipped, and its empty lock: nothing of the user's.
func codexSkeleton(dir string) bool {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return errNotSkeleton
		}
		switch rel, _ := filepath.Rel(dir, p); rel {
		case filepath.Join("config", "config.json"):
			return config.CheckHistorical(config.LegacyContext{Candidates: []config.HistoricalCandidate{{Path: p}}}, config.ReadFileSnapshot)
		case filepath.Join("config", "config.json.lock"):
			if info, err := d.Info(); err != nil || info.Size() != 0 {
				return errNotSkeleton
			}
			return nil
		}
		return errNotSkeleton
	}) == nil
}
