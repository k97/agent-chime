// Package setup sets up, updates, repairs and removes agent notification hooks
// in process, from the engine bundle inside the app.
package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/internal/codexsetup"
	"github.com/777genius/agent-notifications/internal/config"
)

// Env says where setup reads and writes. "" means the real default. Engine is
// the bundled engine binary; FirstRuntime says the record names no runtime yet.
type Env struct {
	Bundle, CodexHome, ControlRoot, Engine string
	FirstRuntime                           bool
}

// Report is what a setup did.
type Report struct {
	InstallDir, HooksPath, BackupPath string
	Warnings                          []string
	SettingsProblem                   string // set when hooks registered but settings did not initialise
}

// The shared lock refuses a context without a deadline.
const timeout = 60 * time.Second

// Codex sets up, updates or repairs the Codex hooks from e.Bundle.
func Codex(ctx context.Context, run engine.Runner, e Env) (Report, error) {
	root, err := controlRoot(e)
	if err != nil {
		return Report{}, err
	}
	// Codex's own commit would name its folder as the record's runtime root.
	if err := prepareRuntime(ctx, run, e.Bundle, e.Engine, root); err != nil {
		return Report{}, err
	}
	codexCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, noHelper := os.Stat(filepath.Join(e.Bundle, "bin", "ClaudeNotifier.app"))
	res, err := codexsetup.Run(codexsetup.Options{
		PluginRoot: e.Bundle, CodexHome: e.CodexHome, ControlRoot: e.ControlRoot,
		RequireNative: noHelper == nil, Context: codexCtx,
	})
	retirePreparation(ctx, run, e.Engine, root, "codex:"+res.HooksPath)
	r := Report{InstallDir: res.InstallDir, HooksPath: res.HooksPath, BackupPath: res.BackupPath, Warnings: res.Warnings}
	var settings *codexsetup.InitializationError
	var ce *config.Error
	switch {
	case errors.As(err, &settings):
		var code config.Code
		if errors.As(err, &ce) {
			code = ce.Code
		}
		r.SettingsProblem = settingsProblem(code) // hooks are registered by now
		return r, nil
	case errors.As(err, &ce) && ce.Code == config.ConfigLegacyImportRequired:
		return r, plainError{legacySettings, err}
	}
	return r, err
}

// RemoveCodex removes the Codex hooks this record set up, keeping other hooks
// and the settings file.
func RemoveCodex(ctx context.Context, e Env) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res, err := codexsetup.Run(codexsetup.Options{CodexHome: e.CodexHome, ControlRoot: e.ControlRoot, Remove: true, Context: ctx})
	if err != nil {
		return err
	}
	// Removal succeeds without change when the record does not know these hooks.
	if codexsetup.HasManagedHooks(res.CodexHome) {
		return errors.New("These Codex hooks were set up by another installation, so they were left in place.")
	}
	return nil
}

type plainError struct {
	msg string
	err error
}

func (e plainError) Error() string { return e.msg }
func (e plainError) Unwrap() error { return e.err }
