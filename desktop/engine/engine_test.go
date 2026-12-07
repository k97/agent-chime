package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/desktop/internal/codexrecord"
	"github.com/777genius/agent-notifications/internal/config"
)

type exitError int

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exitError) ExitCode() int { return int(e) }

type call struct {
	bin       string
	env, args []string
}

// fake records every run and answers with a fixed result.
func fake(out string, err error) (Runner, *[]call) {
	calls := &[]call{}
	return func(ctx context.Context, bin string, env []string, args ...string) (string, error) {
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 10*time.Second {
			return "", errors.New("run without a 10 s timeout")
		}
		*calls = append(*calls, call{bin, env, args})
		return out, err
	}, calls
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func registry(t *testing.T, claudeDir string, entries ...map[string]string) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"version": 2, "plugins": map[string]any{
		"claude-notifications-go@agent-chime": entries,
	}})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(claudeDir, "plugins", "installed_plugins.json"), data)
}

func env(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func rootEnv(root string) []string {
	return []string{"CLAUDE_PLUGIN_ROOT=" + root, "AGENT_NOTIFICATIONS_ROOT=" + root}
}

func TestDiscoverNothingInstalled(t *testing.T) {
	run, calls := fake("", nil)
	got := Discover("linux", t.TempDir(), env(nil), run)
	if len(got) != 2 || got[0].Agent != "claude" || got[1].Agent != "codex" {
		t.Fatalf("installs = %+v", got)
	}
	if got[0].State != Absent || got[1].State != Absent || len(*calls) != 0 {
		t.Fatalf("installs = %+v, calls = %v", got, *calls)
	}
}

func TestDiscoverDefaultLocations(t *testing.T) {
	for _, tc := range []struct{ goos, binary string }{
		{"linux", "claude-notifications"},
		{"darwin", "claude-notifications"},
		{"windows", "claude-notifications-windows-amd64.exe"},
	} {
		t.Run(tc.goos, func(t *testing.T) {
			home, claude := t.TempDir(), t.TempDir()
			codex := filepath.Join(home, ".codex", "claude-notifications-go")
			registry(t, filepath.Join(home, ".claude"),
				map[string]string{"scope": "project", "installPath": t.TempDir()},
				map[string]string{"scope": "user", "installPath": claude})
			for _, root := range []string{claude, codex} {
				write(t, filepath.Join(root, "bin", tc.binary), nil)
				write(t, filepath.Join(root, "bin", "ClaudeNotifier.app", "Contents", "Info.plist"), nil)
			}
			run, calls := fake("agent-chime-engine 1\r\n", nil)
			got := Discover(tc.goos, home, env(nil), run)
			for n, root := range []string{claude, codex} {
				binary := filepath.Join(root, "bin", tc.binary)
				if got[n].Root != root || got[n].Binary != binary || got[n].State != Ready {
					t.Fatalf("install %d = %+v", n, got[n])
				}
				c := (*calls)[n]
				if c.bin != binary || !slices.Equal(c.args, []string{"test-notification", "--probe"}) || !slices.Equal(c.env, rootEnv(root)) {
					t.Fatalf("probe %d = %+v", n, c)
				}
			}
		})
	}
}

func TestDiscoverConfiguredLocations(t *testing.T) {
	claudeDir, claude, codexHome, override := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	registry(t, claudeDir, map[string]string{"scope": "project", "installPath": claude})
	write(t, filepath.Join(claude, "bin", "claude-notifications"), nil)
	vars := map[string]string{"CLAUDE_CONFIG_DIR": claudeDir, "CODEX_HOME": codexHome}
	run, _ := fake("agent-chime-engine 1", nil)

	got := Discover("linux", t.TempDir(), env(vars), run)
	if got[0].Root != claude || got[0].State != Ready {
		t.Fatalf("first entry without a user scope: %+v", got[0])
	}
	if got[1].Root != filepath.Join(codexHome, "claude-notifications-go") || got[1].State != Absent {
		t.Fatalf("codex = %+v", got[1])
	}

	vars["AGENT_CHIME_CLAUDE_ROOT"] = override
	write(t, filepath.Join(override, "bin", "claude-notifications"), nil)
	if got := Discover("linux", t.TempDir(), env(vars), run); got[0].Root != override || got[0].State != Ready {
		t.Fatalf("override: %+v", got[0])
	}
}

func TestDiscoverOriginal(t *testing.T) {
	for name, tc := range map[string]struct {
		out string
		err error
	}{
		"probe fails":  {"Error: unknown command: test-notification", exitError(1)},
		"other output": {"hello", nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, filepath.Join(root, "bin", "claude-notifications"), nil)
			run, _ := fake(tc.out, tc.err)
			got := Discover("linux", t.TempDir(), env(map[string]string{"AGENT_CHIME_CLAUDE_ROOT": root}), run)
			if got[0].State != Original {
				t.Fatalf("claude = %+v", got[0])
			}
		})
	}
}

func TestDiscoverUnusableRegistry(t *testing.T) {
	for name, data := range map[string]string{
		"malformed":     `{"plugins":`,
		"wrong shape":   `{"plugins":[]}`,
		"no entries":    `{"plugins":{"claude-notifications-go@agent-chime":[]}}`,
		"empty path":    `{"plugins":{"claude-notifications-go@agent-chime":[{"scope":"user"}]}}`,
		"relative path": `{"plugins":{"claude-notifications-go@agent-chime":[{"scope":"user","installPath":"."}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			write(t, filepath.Join(home, ".claude", "plugins", "installed_plugins.json"), []byte(data))
			run, calls := fake("agent-chime-engine 1", nil)
			got := Discover("linux", home, env(nil), run)
			if got[0].State != Absent || got[0].Root != "" || got[0].Binary != "" || len(*calls) != 0 {
				t.Fatalf("claude = %+v, calls = %v", got[0], *calls)
			}
		})
	}
}

// Our Claude Code plugin is claude-notifications-go@agent-chime; the same
// plugin from any other marketplace is the original's, never located as ours.
func TestClaudePluginKeys(t *testing.T) {
	for _, tc := range []struct {
		keys []string
		ours bool // located, and registered from the user settings
		orig bool // ClaudePluginInstalled
	}{
		{[]string{"claude-notifications-go@agent-chime"}, true, false},
		{[]string{"claude-notifications-go@claude-notifications-go"}, false, true},
		{[]string{"claude-notifications-go@someone-else"}, false, true},
		{[]string{"claude-notifications-go@agent-chime", "claude-notifications-go@claude-notifications-go"}, true, true},
	} {
		home, root := t.TempDir(), t.TempDir()
		write(t, filepath.Join(root, "bin", "claude-notifications"), nil)
		plugins, enabled := map[string]any{}, map[string]bool{}
		for _, key := range tc.keys {
			plugins[key], enabled[key] = []map[string]string{{"scope": "user", "installPath": root}}, true
		}
		for name, v := range map[string]any{"plugins/installed_plugins.json": map[string]any{"version": 2, "plugins": plugins}, "settings.json": map[string]any{"enabledPlugins": enabled}} {
			data, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(home, ".claude", name), data)
		}
		run, _ := fake("agent-chime-engine 1", nil)
		found := Discover("linux", home, env(nil), run)[0].Root == root
		hooked, how := Registration("claude", home, env(nil))
		if orig := ClaudePluginInstalled(home, env(nil)); found != tc.ours || hooked != tc.ours || orig != tc.orig {
			t.Errorf("%q: located %v, registered %v (%s), original %v", tc.keys, found, hooked, how, orig)
		}
		// Diagnostics say so when only the original's plugin is enabled.
		if want := map[bool]string{true: "plugin enabled in the user settings", false: "the original's plugin is installed, not Agent Chime's"}[tc.ours]; how != want {
			t.Errorf("%q: %q", tc.keys, how)
		}
	}
}

func TestPlay(t *testing.T) {
	root := t.TempDir()
	want := filepath.Join(root, "sounds", "x.mp3")
	for _, state := range []State{Ready, NoHelper, Original} {
		for _, sound := range []string{"${CLAUDE_PLUGIN_ROOT}/sounds/x.mp3", "${AGENT_NOTIFICATIONS_ROOT}/sounds/x.mp3"} {
			run, calls := fake("", nil)
			i := Install{Agent: "claude", Root: root, Binary: "engine", State: state}
			if err := i.Play(context.Background(), run, sound, 0.5); err != nil {
				t.Fatal(err)
			}
			c := (*calls)[0]
			if c.bin != "engine" || !slices.Equal(c.args, []string{"play-sound", want, "--volume", "0.50"}) || !slices.Equal(c.env, rootEnv(root)) {
				t.Fatalf("%s %s: %+v", state, sound, c)
			}
		}
	}
	run, calls := fake("", nil)
	err := Install{Agent: "codex", State: Absent}.Play(context.Background(), run, "x.mp3", 1)
	if err == nil || err.Error() != "Play needs the engine, which isn't installed." || len(*calls) != 0 {
		t.Fatalf("absent: err = %v, calls = %v", err, *calls)
	}
	run, _ = fake("failed to play\n", exitError(1))
	err = Install{Root: root, State: Ready}.Play(context.Background(), run, "x.mp3", 1)
	var exit exitError
	// The user sees only plain words; the engine's output stays in the cause.
	if !errors.As(err, &exit) || err.Error() != "The sound could not be played." || !strings.Contains(errors.Unwrap(err).Error(), "failed to play") {
		t.Fatalf("failure: %v (cause %v)", err, errors.Unwrap(err))
	}
	// No output and a timeout: plain words, the cause still reachable.
	run, _ = fake("", fmt.Errorf("engine did not finish: %w", context.DeadlineExceeded))
	err = Install{Root: root, State: Ready}.Play(context.Background(), run, "x.mp3", 1)
	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != "The sound could not be played. The engine did not answer in time." {
		t.Fatalf("timeout: %v", err)
	}
	run, _ = fake("  \n", exitError(2))
	if err = (Install{Root: root, State: Ready}).Play(context.Background(), run, "x.mp3", 1); err == nil || err.Error() != "The sound could not be played." {
		t.Fatalf("no output: %v", err)
	}
}

func TestPlayRefusesEmptyPath(t *testing.T) {
	run, calls := fake("", nil)
	for _, sound := range []string{"", "  "} {
		err := Install{Root: t.TempDir(), State: Ready}.Play(context.Background(), run, sound, 1)
		if err == nil || err.Error() != "No sound is chosen." {
			t.Fatalf("%q: %v", sound, err)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("engine ran: %+v", *calls)
	}
}

func TestPlayClampsVolume(t *testing.T) {
	for volume, want := range map[float64]string{-1: "0.00", 0: "0.00", 1: "1.00", 2: "1.00", math.Inf(1): "1.00", math.Inf(-1): "0.00"} {
		run, calls := fake("", nil)
		if err := (Install{Root: t.TempDir(), State: Ready}).Play(context.Background(), run, "x.mp3", volume); err != nil {
			t.Fatal(err)
		}
		if got := (*calls)[0].args[3]; got != want {
			t.Fatalf("volume %v: sent %s, want %s", volume, got, want)
		}
	}
	run, calls := fake("", nil)
	if err := (Install{Root: t.TempDir(), State: Ready}).Play(context.Background(), run, "x.mp3", math.NaN()); err != nil || (*calls)[0].args[3] != "0.00" {
		t.Fatalf("NaN: %v %+v", err, *calls)
	}
}

func TestSendTest(t *testing.T) {
	root := t.TempDir()
	ready := Install{Agent: "codex", Root: root, Binary: "engine", State: Ready, goos: "linux"}

	run, calls := fake("", nil)
	if err := ready.SendTest(context.Background(), run, "question"); err != nil {
		t.Fatal(err)
	}
	c := (*calls)[0]
	if c.bin != "engine" || !slices.Equal(c.args, []string{"test-notification", "--agent", "codex", "--status", "question"}) || !slices.Equal(c.env, rootEnv(root)) {
		t.Fatalf("call = %+v", c)
	}

	run, _ = fake("desktop notifications are off\n", exitError(3))
	if err := ready.SendTest(context.Background(), run, "question"); err == nil || err.Error() != "desktop notifications are off" {
		t.Fatalf("exit 3: %v", err)
	}

	run, _ = fake("no helper\n", exitError(1))
	err := ready.SendTest(context.Background(), run, "question")
	var exit exitError
	if !errors.As(err, &exit) || err.Error() != "The test notification could not be sent." || !strings.Contains(errors.Unwrap(err).Error(), "no helper") {
		t.Fatalf("exit 1: %v (cause %v)", err, errors.Unwrap(err))
	}

	for state, want := range map[State]string{
		NoHelper: "Send test needs the notification helper, which isn't installed yet.",
		Original: "Send test needs the Agent Chime build. This agent runs an older engine.",
		Absent:   "Send test needs the engine, which isn't installed.",
	} {
		run, calls := fake("", nil)
		i := ready
		i.State = state
		if err := i.SendTest(context.Background(), run, "question"); err == nil || err.Error() != want || len(*calls) != 0 {
			t.Fatalf("%s: err = %v, calls = %v", state, err, *calls)
		}
	}
}

// On macOS a ready engine also needs the notification helper to send a test.
func TestDiscoverWithoutHelper(t *testing.T) {
	for goos, want := range map[string]State{"darwin": NoHelper, "linux": Ready} {
		root := t.TempDir()
		write(t, filepath.Join(root, "bin", "claude-notifications"), nil)
		run, _ := fake("agent-chime-engine 1", nil)
		i := Discover(goos, t.TempDir(), env(map[string]string{"AGENT_CHIME_CLAUDE_ROOT": root}), run)[0]
		if i.State != want {
			t.Fatalf("%s: %+v", goos, i)
		}
	}
}

func TestSendTestNeedsNotifierOnMacOS(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "bin", "claude-notifications"), nil)
	if err := os.MkdirAll(filepath.Join(root, "bin", "ClaudeNotifier.app"), 0o755); err != nil {
		t.Fatal(err)
	}
	run, _ := fake("agent-chime-engine 1", nil)
	i := Discover("darwin", t.TempDir(), env(map[string]string{"AGENT_CHIME_CLAUDE_ROOT": root}), run)[0]
	if i.State != Ready {
		t.Fatalf("with helper: %+v", i)
	}
	// Removed after the check: refused in plain words, and the engine is not run.
	if err := os.Remove(filepath.Join(root, "bin", "ClaudeNotifier.app")); err != nil {
		t.Fatal(err)
	}
	run, calls := fake("", nil)
	if err := i.SendTest(context.Background(), run, "question"); err == nil || err.Error() != "Send test needs the notification helper, which isn't installed yet." || len(*calls) != 0 {
		t.Fatalf("helper removed: err = %v, calls = %v", err, *calls)
	}
}

func TestSounds(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "sounds", "zz-fixture.mp3"), nil)
	var found []string
	for _, s := range Sounds(root) {
		if s.Source == "builtin" {
			found = append(found, s.Path)
		}
	}
	if !slices.Equal(found, []string{"${AGENT_NOTIFICATIONS_ROOT}/sounds/zz-fixture.mp3"}) {
		t.Fatalf("bundled = %v", found)
	}
	// Without a bundle there are no bundled sounds, not some other root's.
	for _, root := range []string{"", t.TempDir()} {
		for _, s := range Sounds(root) {
			if s.Source == "builtin" {
				t.Fatalf("root %q lists %s", root, s.Path)
			}
		}
	}
}

func TestSoundPacks(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{
		"zz-fixture.mp3",
		"packs/CREDITS.md",
		"packs/.hidden/h.wav",
		"packs/alpha/a.wav",
		"packs/alpha/B.MP3",
		"packs/alpha/.DS_Store",
		"packs/alpha/._a.wav",
		"packs/alpha/LICENSE",
		"packs/alpha/README.md",
		"packs/alpha/notes.markdown",
		"packs/alpha/sub/deep.wav",
		"packs/alpha/a$b.wav", // the engine would expand "$" in a stored path
		"packs/do$h/c.wav",
		"packs/beta/a.wav",
	} {
		write(t, filepath.Join(root, "sounds", filepath.FromSlash(name)), nil)
	}
	var found []string
	for _, s := range Sounds(root) {
		if s.Source == "builtin" {
			found = append(found, s.Name+" | "+s.Format+" | "+s.Path)
		}
	}
	const dir = "${AGENT_NOTIFICATIONS_ROOT}/sounds/"
	want := []string{
		"zz-fixture | mp3 | " + dir + "zz-fixture.mp3",
		"B (alpha) | mp3 | " + dir + "packs/alpha/B.MP3",
		"a (alpha) | wav | " + dir + "packs/alpha/a.wav",
		"a (beta) | wav | " + dir + "packs/beta/a.wav",
	}
	if !slices.Equal(found, want) {
		t.Fatalf("bundled:\n%s", strings.Join(found, "\n"))
	}
	// Without a root nothing is read from the working directory.
	t.Chdir(root)
	for _, s := range Sounds("") {
		if s.Source == "builtin" {
			t.Fatalf("no root lists %s", s.Path)
		}
	}
}

// TestExecHelper is the child process of TestExecRunner.
func TestExecHelper(t *testing.T) {
	if os.Getenv("ENGINE_TEST_HELPER") != "1" {
		return
	}
	fmt.Fprint(os.Stdout, "out="+os.Getenv("ENGINE_TEST_VALUE")+";"+os.Getenv("ENGINE_TEST_INHERITED"))
	fmt.Fprint(os.Stderr, ";err="+os.Args[len(os.Args)-1])
	os.Exit(3)
}

func TestExecRunner(t *testing.T) {
	t.Setenv("ENGINE_TEST_VALUE", "parent")
	t.Setenv("ENGINE_TEST_INHERITED", "kept")
	out, err := ExecRunner(context.Background(), os.Args[0],
		[]string{"ENGINE_TEST_HELPER=1", "ENGINE_TEST_VALUE=given"},
		"-test.run=^TestExecHelper$", "--", "$HOME; a b")
	var exit interface{ ExitCode() int }
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("err = %v, out = %q", err, out)
	}
	if out != "out=given;kept;err=$HOME; a b" {
		t.Fatalf("out = %q", out)
	}
}

func TestDiscoverCodexPlugin(t *testing.T) {
	home := t.TempDir()
	codexHome := filepath.Join(home, ".codex")
	codexrecord.Plugin(t, codexHome, true, "1.9.0", "1.51.6", "1.10.0", "notes")
	newest := filepath.Join(codexHome, "plugins", "cache", "claude-notifications-go", "claude-notifications-go", "1.51.6")
	run, calls := fake("", nil)

	// The plugin is there, its engine is not: installed, but nothing to run.
	got := Discover("darwin", home, env(nil), run)[1]
	if got.Root != newest || got.State != NotDownloaded || len(*calls) != 0 {
		t.Fatalf("codex = %+v, calls %v", got, *calls)
	}
	if err := got.Play(context.Background(), run, "${AGENT_NOTIFICATIONS_ROOT}/sounds/task-complete.mp3", 1); err == nil || !strings.Contains(err.Error(), "installed without it") || len(*calls) != 0 {
		t.Fatalf("Play = %v, calls %v", err, *calls)
	}
	if err := got.SendTest(context.Background(), run, "question"); err == nil || !strings.Contains(err.Error(), "installed without it") || len(*calls) != 0 {
		t.Fatalf("SendTest = %v, calls %v", err, *calls)
	}
	if hooked, how := Registration("codex", home, env(nil)); !hooked || how != "plugin enabled in config.toml" {
		t.Fatalf("Registration = %v, %q", hooked, how)
	}

	// With its engine there, the probe decides: an upstream build is Original.
	write(t, filepath.Join(newest, "bin", "claude-notifications"), nil)
	if got = Discover("darwin", home, env(nil), run)[1]; got.Root != newest || got.State != Original || len(*calls) != 1 || (*calls)[0].bin != filepath.Join(newest, "bin", "claude-notifications") {
		t.Fatalf("downloaded: %+v, calls %v", got, *calls)
	}

	// An engine set up in CODEX_HOME/claude-notifications-go keeps precedence while its binary is there.
	setup := filepath.Join(codexHome, "claude-notifications-go")
	write(t, filepath.Join(setup, "sounds", "x.mp3"), nil)
	if got = Discover("darwin", home, env(nil), run)[1]; got.Root != newest {
		t.Fatalf("setup folder without binary: %+v", got)
	}
	write(t, filepath.Join(setup, "bin", "claude-notifications"), nil)
	if got = Discover("darwin", home, env(nil), run)[1]; got.Root != setup {
		t.Fatalf("setup folder with binary: %+v", got)
	}
}

func TestCodexPluginRegistration(t *testing.T) {
	for _, tc := range []struct {
		enabled bool
		hooked  bool
		how     string
	}{
		{true, true, "plugin enabled in config.toml"},
		{false, false, "plugin disabled in config.toml"},
	} {
		home := t.TempDir()
		codexrecord.Plugin(t, filepath.Join(home, ".codex"), tc.enabled)
		if hooked, how := Registration("codex", home, env(nil)); hooked != tc.hooked || how != tc.how {
			t.Errorf("enabled = %v: %v, %q", tc.enabled, hooked, how)
		}
	}
	// No plugin and no hooks: today's words.
	if hooked, how := Registration("codex", t.TempDir(), env(nil)); hooked || how != "no engine hooks in hooks.json" {
		t.Errorf("nothing: %v, %q", hooked, how)
	}
}

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		bundled, installed string
		want               bool
	}{
		{"2.0.0", "1.51.6", true},
		{"2.0.0", "2.0.0", false},
		{"2.0.0", "2.1.0", false},
		{"2.0.0", "", false},
		{"2.0.10", "2.0.9", true},
		{"", "1.0.0", false},
	} {
		if got := Newer(tc.bundled, tc.installed); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v", tc.bundled, tc.installed, got)
		}
	}
}

func TestPluginVersion(t *testing.T) {
	if got := PluginVersion(filepath.Join("..", "..")); got != config.ConsumerVersion {
		t.Fatalf("PluginVersion = %q, want %q", got, config.ConsumerVersion)
	}
	if got := PluginVersion(t.TempDir()); got != "" {
		t.Fatalf("no plugin.json: %q", got)
	}
}

// A config.toml the user also edits: a comment after enabled and other tables.
func TestPluginEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	for _, value := range []string{"true", "false"} {
		write(t, path, []byte(`model = "x"

[plugins."claude-notifications-go@claude-notifications-go"]
enabled = `+value+` # set by Codex

[hooks.state."claude-notifications-go@claude-notifications-go:hooks/hooks.json:stop:0:0"]
enabled = false
`))
		if enabled, listed := PluginEnabled(path); !listed || enabled != (value == "true") {
			t.Errorf("enabled = %s: %v, %v", value, enabled, listed)
		}
	}
}

// The OpenCode and Gemini CLI folders are found as the engine finds them.
func TestAgentDirOpenCodeGemini(t *testing.T) {
	for _, tc := range []struct {
		agent string
		env   map[string]string
		want  string
	}{
		{"opencode", nil, "/h/.config/opencode"},
		{"opencode", map[string]string{"XDG_CONFIG_HOME": "/x"}, "/x/opencode"},
		{"opencode", map[string]string{"XDG_CONFIG_HOME": "/x", "OPENCODE_CONFIG_DIR": " /o "}, "/o"},
		{"gemini", nil, "/h/.gemini"},
		{"gemini", map[string]string{"GEMINI_CLI_HOME": "/g"}, "/g/.gemini"},
	} {
		if got := AgentDir(tc.agent, "/h", func(k string) string { return tc.env[k] }); got != filepath.FromSlash(tc.want) {
			t.Errorf("%s %v: %s", tc.agent, tc.env, got)
		}
	}
}

// agy keeps its state in ~/.gemini/antigravity-cli; ~/.gemini/config (the hook file) is not it.
func TestAgentDirAntigravity(t *testing.T) {
	want := filepath.FromSlash("/h/.gemini/antigravity-cli")
	for _, env := range []map[string]string{nil, {"GEMINI_CLI_HOME": "/g"}} {
		if got := AgentDir("antigravity", "/h", func(k string) string { return env[k] }); got != want {
			t.Errorf("%v: %s, want %s", env, got, want)
		}
	}
}
