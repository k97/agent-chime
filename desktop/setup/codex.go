// Package setup sets up, updates, repairs and removes agent notification hooks
// in process, from the engine bundle inside the app.
package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/777genius/agent-notifications/internal/codexsetup"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// Env says where setup reads and writes. "" means the real default.
type Env struct{ Bundle, CodexHome, ControlRoot string }

// Report is what a setup did.
type Report struct {
	InstallDir, HooksPath, BackupPath string
	Warnings                          []string
	SettingsProblem                   string // set when hooks registered but settings did not initialise
}

// The shared lock refuses a context without a deadline.
const timeout = 60 * time.Second

// Codex sets up, updates or repairs the Codex hooks from e.Bundle.
func Codex(ctx context.Context, e Env) (Report, error) {
	control := e.ControlRoot
	if control == "" {
		var err error
		if control, err = installruntime.ControlRoot(); err != nil {
			return Report{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, noHelper := os.Stat(filepath.Join(e.Bundle, "bin", "ClaudeNotifier.app"))
	res, err := codexsetup.Run(codexsetup.Options{
		PluginRoot: e.Bundle, CodexHome: e.CodexHome, ControlRoot: control, RuntimeRoot: filepath.Join(control, "runtime"),
		RequireNative: noHelper == nil, Context: ctx,
	})
	r := Report{InstallDir: res.InstallDir, HooksPath: res.HooksPath, BackupPath: res.BackupPath, Warnings: res.Warnings}
	var settings *codexsetup.InitializationError
	var ce *config.Error
	switch {
	case errors.As(err, &settings):
		r.SettingsProblem = settings.Error()
		return r, nil
	case errors.As(err, &ce) && ce.Code == config.ConfigLegacyImportRequired:
		return r, plainError{"Notification settings from an earlier version were found. Setup stopped so they are not lost; nothing was changed.", err}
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
