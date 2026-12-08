package setup

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/testenv"
)

// recorder is a fake engine: it records each run (binary first) and answers
// with out and err, or with fail when the command is failCommand.
type recorder struct {
	calls       [][]string
	out         string
	err         error
	failCommand string
	fail        string
	t           *testing.T
}

func (r *recorder) run(ctx context.Context, bin string, env []string, args ...string) (string, error) {
	// The engine allows itself 90 s with --desktop; it must never be cut off before that.
	if d, ok := ctx.Deadline(); !ok || time.Until(d) < 119*time.Second {
		r.t.Errorf("run %v: deadline %v, want 120 s", args, d)
	}
	if env != nil {
		r.t.Errorf("run %v: env %v", args, env)
	}
	r.calls = append(r.calls, append([]string{bin}, args...))
	if len(args) > 0 && args[0] == r.failCommand {
		return r.fail, errors.New("exit status 1")
	}
	return r.out, r.err
}

var _ engine.Runner = (&recorder{}).run

// engineEnv isolates the environment and names a bundle, engine and control
// root that are never touched: the fake engine runs nothing.
func engineEnv(t *testing.T, first bool) (Env, string) {
	t.Helper()
	testenv.Set(t, t.TempDir())
	for _, k := range []string{"XDG_CONFIG_HOME", "OPENCODE_CONFIG_DIR", "GEMINI_CLI_HOME"} {
		t.Setenv(k, "")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	return Env{Bundle: "/b", Engine: "/b/bin/claude-notifications-x", ControlRoot: "/c", FirstRuntime: first}, home
}

func wantCalls(t *testing.T, got, want [][]string) {
	t.Helper()
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("runs:\n%q\nwant\n%q", got, want)
	}
}

func installArgs(command string, first bool, folders ...string) []string {
	args := []string{"/b/bin/claude-notifications-x", command, "install", "--binary", "/b/bin/claude-notifications-x", "--desktop",
		"--native-app", "/b/bin/ClaudeNotifier.app", "--control-root", "/c"}
	if first {
		args = append(args, "--runtime-root", filepath.Join("/c", "runtime"))
	}
	return append(args, folders...)
}

var configInit = []string{"/b/bin/claude-notifications-x", "config", "init", "--json"}

func TestOpenCodeInstallArgs(t *testing.T) {
	for _, first := range []bool{false, true} {
		e, home := engineEnv(t, first)
		r := &recorder{t: t}
		if _, err := OpenCode(context.Background(), r.run, e); err != nil {
			t.Fatal(err)
		}
		wantCalls(t, r.calls, [][]string{installArgs("setup-opencode", first, "--home", home), configInit})
	}
	// The folders the engine would read from the environment are passed explicitly.
	e, home := engineEnv(t, false)
	t.Setenv("XDG_CONFIG_HOME", "/x")
	t.Setenv("OPENCODE_CONFIG_DIR", " /o ")
	r := &recorder{t: t}
	if _, err := OpenCode(context.Background(), r.run, e); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, r.calls, [][]string{installArgs("setup-opencode", false, "--home", home, "--xdg-config-home", "/x", "--opencode-config-dir", "/o"), configInit})
}

func TestGeminiInstallArgs(t *testing.T) {
	for _, first := range []bool{false, true} {
		e, home := engineEnv(t, first)
		r := &recorder{t: t}
		if _, err := Gemini(context.Background(), r.run, e); err != nil {
			t.Fatal(err)
		}
		wantCalls(t, r.calls, [][]string{installArgs("setup-gemini", first, "--home", home), configInit})
	}
	e, home := engineEnv(t, true)
	t.Setenv("GEMINI_CLI_HOME", "/g")
	r := &recorder{t: t}
	if _, err := Gemini(context.Background(), r.run, e); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, r.calls, [][]string{installArgs("setup-gemini", true, "--home", home, "--gemini-home", "/g"), configInit})
}

// Antigravity takes Gemini's flags minus --gemini-home, whatever GEMINI_CLI_HOME says.
func TestAntigravityInstallArgs(t *testing.T) {
	for _, first := range []bool{false, true} {
		e, home := engineEnv(t, first)
		t.Setenv("GEMINI_CLI_HOME", "/g")
		r := &recorder{t: t}
		if _, err := Antigravity(context.Background(), r.run, e); err != nil {
			t.Fatal(err)
		}
		wantCalls(t, r.calls, [][]string{installArgs("setup-antigravity", first, "--home", home), configInit})
		for _, a := range r.calls[0] {
			if a == "--gemini-home" {
				t.Fatalf("passed --gemini-home: %q", r.calls[0])
			}
		}
	}
	e, _ := engineEnv(t, false)
	r := &recorder{t: t}
	if _, err := RemoveAntigravity(context.Background(), r.run, e); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, r.calls, [][]string{{"/b/bin/claude-notifications-x", "setup-antigravity", "remove", "--control-root", "/c"}})
}

func TestRemoveArgs(t *testing.T) {
	e, _ := engineEnv(t, true) // FirstRuntime never reaches a removal
	r := &recorder{t: t}
	_, openErr := RemoveOpenCode(context.Background(), r.run, e)
	_, geminiErr := RemoveGemini(context.Background(), r.run, e)
	if err := errors.Join(openErr, geminiErr); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, r.calls, [][]string{
		{"/b/bin/claude-notifications-x", "setup-opencode", "remove", "--control-root", "/c"},
		{"/b/bin/claude-notifications-x", "setup-gemini", "remove", "--control-root", "/c"},
	})
	// "" is the real default control root, named explicitly.
	root, err := installruntime.ControlRoot()
	if err != nil {
		t.Fatal(err)
	}
	e.ControlRoot, r.calls = "", nil
	if _, err := RemoveGemini(context.Background(), r.run, e); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, r.calls, [][]string{{"/b/bin/claude-notifications-x", "setup-gemini", "remove", "--control-root", root}})
}

// A failed engine run is the engine's own last line, without the command name
// or the process error; setup stops there.
func TestEngineFailureIsPlain(t *testing.T) {
	e, _ := engineEnv(t, false)
	cause := errors.New("exit status 1")
	r := &recorder{t: t, out: "working\nsetup-opencode: runtime root mismatch\n\n", err: cause}
	_, err := OpenCode(context.Background(), r.run, e)
	if err == nil || err.Error() != "runtime root mismatch" || !errors.Is(err, cause) {
		t.Fatalf("err = %v", err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("ran on after the failure: %q", r.calls)
	}
	r = &recorder{t: t, err: cause}
	if _, err := RemoveGemini(context.Background(), r.run, e); err == nil || err.Error() != "The engine could not run." {
		t.Fatalf("no output: %v", err)
	}
}

// Settings that fail to initialise after the agent is set up are a note, not a failure.
func TestEngineSettingsProblem(t *testing.T) {
	e, _ := engineEnv(t, false)
	r := &recorder{t: t, out: "setup-gemini: the old entry was left in place.\nGemini notifications install complete\n",
		failCommand: "config", fail: `{"errorCode":"ConfigInvalid"}` + "\nConfigInvalid\n"}
	got, err := Gemini(context.Background(), r.run, e)
	if err != nil {
		t.Fatal(err)
	}
	if got.SettingsProblem != "Notification settings could not be set up. Open the settings file from Preferences to check it. (ConfigInvalid)" || !slices.Equal(got.Warnings, []string{"the old entry was left in place."}) {
		t.Fatalf("report %+v", got)
	}
	if !strings.Contains(strings.Join(r.calls[1], " "), "config init --json") {
		t.Fatalf("runs %q", r.calls)
	}
	// The engine's error code decides the words; no code, no parentheses.
	for fail, want := range map[string]string{
		`{"errorCode":"ConfigPermissionDenied","permissionFailure":{"path":"/x"}}` + "\n": "Notification settings could not be set up. Open the settings file from Preferences to check it. (ConfigPermissionDenied)",
		"":                   "Notification settings could not be set up. Open the settings file from Preferences to check it.",
		"config: not json\n": "Notification settings could not be set up. Open the settings file from Preferences to check it.",
	} {
		r := &recorder{t: t, failCommand: "config", fail: fail}
		if got, err := OpenCode(context.Background(), r.run, e); err != nil || got.SettingsProblem != want {
			t.Errorf("%q: %q, %v", fail, got.SettingsProblem, err)
		}
	}
	// Earlier settings: the agent is already set up and they were left as they are, so it says so.
	legacy := `{"errorCode":"ConfigLegacyImportRequired"}` + "\nConfigLegacyImportRequired\n"
	for name, install := range map[string]func(context.Context, engine.Runner, Env) (Report, error){"OpenCode": OpenCode, "Gemini CLI": Gemini} {
		r := &recorder{t: t, failCommand: "config", fail: legacy}
		want := "Notification settings from an earlier version were found and were left as they are."
		if got, err := install(context.Background(), r.run, e); err != nil || got.SettingsProblem != want {
			t.Errorf("%s: %q, %v", name, got.SettingsProblem, err)
		}
	}
}

// Remove returns the engine's notices; a failed removal returns none.
func TestRemoveAntigravityNotices(t *testing.T) {
	const notice = `has an "agent-chime" entry that was changed after Agent Chime wrote it; it was left in place. Remove it yourself if you no longer want it.`
	out := "setup-antigravity: /Users/someone/.gemini/config/hooks.json " + notice + "\nAntigravity notifications remove complete\n"
	e, _ := engineEnv(t, false)
	r := &recorder{t: t, out: out}
	got, err := RemoveAntigravity(context.Background(), r.run, e)
	if want := []string{"/Users/someone/.gemini/config/hooks.json " + notice}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %q, %v", got, err)
	}
	r.err = errors.New("exit status 1")
	if got, err := RemoveAntigravity(context.Background(), r.run, e); got != nil || err == nil {
		t.Fatalf("failed removal = %q, %v", got, err)
	}
}
