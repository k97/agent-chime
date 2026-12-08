package setup

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// The engine allows itself 90 s with --desktop; it is never cut off mid-transaction.
const engineTimeout = 120 * time.Second

// OpenCode sets up or repairs OpenCode with the bundled engine e.Engine.
func OpenCode(ctx context.Context, run engine.Runner, e Env) (Report, error) {
	return install(ctx, run, e, "setup-opencode", folder("--xdg-config-home", "XDG_CONFIG_HOME"), folder("--opencode-config-dir", "OPENCODE_CONFIG_DIR"))
}

// Gemini sets up or repairs Gemini CLI with the bundled engine e.Engine.
func Gemini(ctx context.Context, run engine.Runner, e Env) (Report, error) {
	return install(ctx, run, e, "setup-gemini", folder("--gemini-home", "GEMINI_CLI_HOME"))
}

// Antigravity sets up or repairs Antigravity CLI (agy) with the bundled engine e.Engine.
func Antigravity(ctx context.Context, run engine.Runner, e Env) (Report, error) {
	return install(ctx, run, e, "setup-antigravity")
}

// RemoveOpenCode removes what the record set up for OpenCode.
func RemoveOpenCode(ctx context.Context, run engine.Runner, e Env) ([]string, error) {
	return remove(ctx, run, e, "setup-opencode")
}

// RemoveGemini removes what the record set up for Gemini CLI.
func RemoveGemini(ctx context.Context, run engine.Runner, e Env) ([]string, error) {
	return remove(ctx, run, e, "setup-gemini")
}

// RemoveAntigravity removes what the record set up for Antigravity CLI.
func RemoveAntigravity(ctx context.Context, run engine.Runner, e Env) ([]string, error) {
	return remove(ctx, run, e, "setup-antigravity")
}

// folder passes the agent folder the engine would read from variable, explicitly.
func folder(flag, variable string) []string {
	if v := strings.TrimSpace(os.Getenv(variable)); v != "" {
		return []string{flag, v}
	}
	return nil
}

func install(ctx context.Context, run engine.Runner, e Env, command string, folders ...[]string) (Report, error) {
	root, err := controlRoot(e)
	if err != nil {
		return Report{}, err
	}
	home, _ := os.UserHomeDir()
	args := []string{command, "install", "--binary", e.Engine, "--desktop", "--native-app", filepath.Join(e.Bundle, "bin", "ClaudeNotifier.app"), "--control-root", root}
	if e.FirstRuntime { // any other value than the recorded root is refused
		args = append(args, "--runtime-root", filepath.Join(root, "runtime"))
	}
	args = append(args, "--home", home)
	for _, f := range folders {
		args = append(args, f...)
	}
	out, err := runEngine(ctx, run, e.Engine, args...)
	if err != nil {
		return Report{}, err
	}
	r := Report{Warnings: notes(out, command)}
	r.SettingsProblem = initSettings(ctx, run, e.Engine)
	return r, nil
}

// initSettings creates the settings file if missing, and says in words what
// went wrong, "" when nothing did.
func initSettings(ctx context.Context, run engine.Runner, bin string) string {
	out, err := runEngine(ctx, run, bin, "config", "init", "--json")
	if err == nil {
		return ""
	}
	var printed struct{ ErrorCode config.Code }
	for _, line := range strings.Split(out, "\n") {
		if json.Unmarshal([]byte(line), &printed) == nil && printed.ErrorCode != "" {
			break
		}
	}
	return settingsProblem(printed.ErrorCode)
}

// legacySettings is Codex's refusal before it changes anything.
const legacySettings = "Notification settings from an earlier version were found. Setup stopped so they are not lost; nothing was changed."

// settingsProblem puts a settings failure after a successful setup in words,
// from the settings error code ("" when there is none). The result line
// already says the agent is set up.
func settingsProblem(code config.Code) string {
	const text = "Notification settings could not be set up. Open the settings file from Preferences to check it."
	switch code {
	case config.ConfigLegacyImportRequired: // the agent is set up; the earlier settings are kept
		return "Notification settings from an earlier version were found and were left as they are."
	case "":
		return text
	}
	return text + " (" + string(code) + ")"
}

// notes are the engine's notices in out: each line it prefixed with command.
func notes(out, command string) (found []string) {
	for _, line := range strings.Split(out, "\n") {
		if note, ok := strings.CutPrefix(strings.TrimSpace(line), command+": "); ok {
			found = append(found, note)
		}
	}
	return found
}

// remove returns the engine's notices, such as an entry it left in place.
func remove(ctx context.Context, run engine.Runner, e Env, command string) ([]string, error) {
	root, err := controlRoot(e)
	if err != nil {
		return nil, err
	}
	out, err := runEngine(ctx, run, e.Engine, command, "remove", "--control-root", root)
	if err != nil {
		return nil, err
	}
	return notes(out, command), nil
}

// controlRoot names the real default explicitly: the engine is run with flags.
func controlRoot(e Env) (string, error) {
	if e.ControlRoot != "" {
		return e.ControlRoot, nil
	}
	return installruntime.ControlRoot()
}

// runEngine runs the engine; see runPlain.
func runEngine(ctx context.Context, run engine.Runner, bin string, args ...string) (string, error) {
	return runPlain(ctx, run, engineTimeout, "The engine", bin, nil, args...)
}

// runPlain runs bin, named who in its errors, for at most limit. A failure
// reads as its own last line of output, without the command name, and keeps
// the process error as its cause.
func runPlain(ctx context.Context, run engine.Runner, limit time.Duration, who, bin string, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, err := run(ctx, bin, env, args...)
	if err == nil {
		return out, nil
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	msg := strings.TrimPrefix(strings.TrimSpace(lines[len(lines)-1]), args[0]+": ")
	switch {
	case ctx.Err() != nil:
		msg = who + " did not answer in time."
	case msg == "":
		msg = who + " could not run."
	}
	return out, plainError{msg, err}
}
