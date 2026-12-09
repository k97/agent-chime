package setup

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/desktop/internal/setuptest"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/testenv"
)

const pinned = "k97/agent-chime#claude-marketplace"

// claudeFake stands in for claude, the bundled engine, bash, lsregister and
// the plugin's engine; nothing runs. It records each run and changes the record
// and Claude Code's files as they would, so later steps read what they expect.
type claudeFake struct {
	t        *testing.T
	e        ClaudeEnv
	plugin   string            // where plugin install puts the plugin
	version  string            // the version plugin install puts there
	enabled  bool              // plugin install enables it in the user settings
	unlisted bool              // plugin install leaves it out of the registry
	probe    string            // what the plugin's engine answers
	fail     map[string]string // a run whose arguments start with a key fails, printing its value
	calls    [][]string
	envs     [][]string
}

// newClaudeFake isolates the environment and names a bundle, engine and
// control root in temp folders. The bundle's plugin version is 2.0.0.
func newClaudeFake(t *testing.T) *claudeFake {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the app sets up Claude Code on macOS only")
	}
	testenv.Set(t, t.TempDir())
	bundle, claudeDir := t.TempDir(), os.Getenv("CLAUDE_CONFIG_DIR")
	writeFile(t, filepath.Join(bundle, ".claude-plugin", "plugin.json"), `{"version":"2.0.0"}`)
	e := ClaudeEnv{Claude: "/opt/x/claude", ClaudeDir: claudeDir, Bundle: bundle, Engine: filepath.Join(bundle, "bin", "claude-notifications-darwin-arm64"),
		ControlRoot: filepath.Join(t.TempDir(), "control"), Home: os.Getenv("HOME")}
	plugin := filepath.Join(claudeDir, "plugins", "cache", "agent-chime", "claude-notifications-go", "2.0.0")
	return &claudeFake{t: t, e: e, plugin: plugin, version: "2.0.0", enabled: true, probe: "agent-chime-engine 1", fail: map[string]string{}}
}

func (f *claudeFake) run(ctx context.Context, bin string, env []string, args ...string) (string, error) {
	limit := 120 * time.Second
	if bin == "/bin/bash" {
		limit = 300 * time.Second
	}
	if d, ok := ctx.Deadline(); !ok || time.Until(d) > limit || time.Until(d) < limit-time.Second {
		f.t.Errorf("%s %q: deadline in %v, want %v", bin, args, time.Until(d), limit)
	}
	line := strings.Join(args, " ")
	if strings.HasPrefix(line, "plugin marketplace add") && line != "plugin marketplace add "+pinned {
		f.t.Errorf("marketplace added unpinned: %q", args)
	}
	f.calls, f.envs = append(f.calls, append([]string{bin}, args...)), append(f.envs, env)
	for prefix, out := range f.fail {
		if strings.HasPrefix(line, prefix) {
			return out, errors.New("exit status 1")
		}
	}
	switch {
	case bin == f.e.Claude && (strings.HasPrefix(line, "plugin install") || strings.HasPrefix(line, "plugin update")):
		f.install()
	case bin == f.e.Engine && slices.Contains(args, "--remove"):
		f.commit(func(l *installruntime.Ledger) { delete(l.Consumers, args[slices.Index(args, "--consumer")+1]) })
	case bin == f.e.Engine && slices.Contains(args, PreparationConsumerID):
		f.commit(func(l *installruntime.Ledger) {
			l.RuntimeRoot = filepath.Join(f.e.ControlRoot, "runtime")
			l.Consumers[PreparationConsumerID] = installruntime.Consumer{RuntimeRoot: l.RuntimeRoot}
		})
	case bin == f.e.Engine && slices.Contains(args, "--relocate-versioned-cache") || bin == "/bin/bash":
		f.commit(func(l *installruntime.Ledger) {
			l.Consumers[ClaudeConsumerID] = installruntime.Consumer{RuntimeRoot: f.plugin}
			if l.RuntimeRoot == "" { // the first commit names the record's root
				l.RuntimeRoot = f.plugin
			}
		})
		if bin == f.e.Engine {
			return "/native/ClaudeNotifier.app\n", nil
		}
	case bin == filepath.Join(f.plugin, "bin", "claude-notifications"):
		return f.probe + "\n", nil
	}
	return "", nil
}

// install is plugin install: Claude Code lists, unpacks and enables the plugin.
func (f *claudeFake) install() {
	plugins := map[string]any{"version": 2, "plugins": map[string]any{"claude-notifications-go@agent-chime": []map[string]string{{"scope": "user", "installPath": f.plugin}}}}
	if data, _ := json.Marshal(plugins); !f.unlisted {
		writeFile(f.t, filepath.Join(f.e.ClaudeDir, "plugins", "installed_plugins.json"), string(data))
	}
	writeFile(f.t, filepath.Join(f.plugin, ".claude-plugin", "plugin.json"), `{"version":"`+f.version+`"}`)
	data, _ := json.Marshal(map[string]any{"enabledPlugins": map[string]bool{"claude-notifications-go@agent-chime": f.enabled}})
	writeFile(f.t, filepath.Join(f.e.ClaudeDir, "settings.json"), string(data))
}

func (f *claudeFake) commit(change func(*installruntime.Ledger)) {
	l := f.ledger()
	change(&l)
	setuptest.Record(f.t, f.e.ControlRoot, l.RuntimeRoot, l.Consumers)
}

func (f *claudeFake) ledger() installruntime.Ledger {
	l, _, err := installruntime.ReadOwnership(f.e.ControlRoot)
	if err != nil {
		f.t.Fatal(err)
	}
	return l
}

// consumers is the record's consumer names, sorted.
func (f *claudeFake) consumers() []string { return slices.Sorted(maps.Keys(f.ledger().Consumers)) }

// The exact runs, by name.
func (f *claudeFake) step(name string) []string {
	eng, root, c, key := f.e.Engine, f.e.ControlRoot, f.e.Claude, "claude-notifications-go@agent-chime"
	stage, prepared := filepath.Join(f.e.Bundle, "bin"), filepath.Join(root, "runtime", "bin")
	return map[string][]string{
		"prepare": {eng, "internal-install-runtime", "--stage", stage, "--target", prepared, "--entry", "claude-notifications-darwin-arm64",
			"--consumer", PreparationConsumerID, "--control-root", root},
		"add":     {c, "plugin", "marketplace", "add", pinned},
		"update":  {c, "plugin", "marketplace", "update", "agent-chime"},
		"install": {c, "plugin", "install", key},
		"upgrade": {c, "plugin", "update", key},
		"runtime": {eng, "internal-install-runtime", "--stage", stage, "--target", filepath.Join(f.plugin, "bin"), "--entry", "claude-notifications-darwin-arm64",
			"--require-native", "--relocate-versioned-cache", "--print-native-path", "--control-root", root},
		"lsregister": {"/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister", "-f", "/native/ClaudeNotifier.app"},
		"script":     {"/bin/bash", filepath.Join(f.plugin, "bin", "install.sh")},
		"config":     {eng, "config", "init", "--json"},
		"probe":      {filepath.Join(f.plugin, "bin", "claude-notifications"), "test-notification", "--probe"},
		"retire":     {eng, "internal-install-runtime", "--remove", "--consumer", PreparationConsumerID, "--target", prepared, "--control-root", root},
		"unhook":     {eng, "internal-install-runtime", "--remove", "--consumer", ClaudeConsumerID, "--target", filepath.Join(f.plugin, "bin"), "--control-root", root},
		"uninstall":  {c, "plugin", "uninstall", key},
		"unlist":     {c, "plugin", "marketplace", "remove", "agent-chime"},
	}[name]
}

func (f *claudeFake) want(names ...string) {
	f.t.Helper()
	var want [][]string
	for _, n := range names {
		want = append(want, f.step(n))
	}
	wantCalls(f.t, f.calls, want)
	f.calls, f.envs = nil, nil
}

func (f *claudeFake) setUp() (Report, error) { return Claude(context.Background(), f.run, f.e) }

var claudeSteps = []string{"add", "install", "runtime", "lsregister", "config", "probe"}

// Claude Code alone on a fresh record: the shared runtime is prepared first,
// so the record's root is never Claude Code's plugin folder, and retired last.
func TestClaudeFreshRecord(t *testing.T) {
	f := newClaudeFake(t)
	r, err := f.setUp()
	if err != nil || len(r.Warnings) != 0 || r.SettingsProblem != "" {
		t.Fatalf("Claude = %+v, %v", r, err)
	}
	f.want(slices.Concat([]string{"prepare"}, claudeSteps, []string{"retire"})...)
	if l := f.ledger(); l.RuntimeRoot != filepath.Join(f.e.ControlRoot, "runtime") || !slices.Equal(f.consumers(), []string{ClaudeConsumerID}) {
		t.Fatalf("record: root %s, consumers %v", l.RuntimeRoot, f.consumers())
	}
}

// A preparation entry left by an earlier failed run: no second one, and it is
// retired once Claude Code's runtime step has committed.
func TestClaudeLeftoverPreparation(t *testing.T) {
	f := newClaudeFake(t)
	runtimeRoot := filepath.Join(f.e.ControlRoot, "runtime")
	setuptest.Record(t, f.e.ControlRoot, runtimeRoot, map[string]installruntime.Consumer{PreparationConsumerID: {RuntimeRoot: runtimeRoot}})
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	f.want(append(claudeSteps, "retire")...)
	if !slices.Equal(f.consumers(), []string{ClaudeConsumerID}) {
		t.Fatalf("consumers %v", f.consumers())
	}
}

// Codex or OpenCode set up first named the root: nothing is prepared or retired.
func TestClaudeRootAlreadySet(t *testing.T) {
	f := newClaudeFake(t)
	runtimeRoot := filepath.Join(f.e.ControlRoot, "runtime")
	setuptest.Record(t, f.e.ControlRoot, runtimeRoot, map[string]installruntime.Consumer{"opencode-notifications": {Commands: []string{filepath.Join(runtimeRoot, "e")}}})
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	f.want(claudeSteps...)
	if !slices.Equal(f.consumers(), []string{ClaudeConsumerID, "opencode-notifications"}) || f.ledger().RuntimeRoot != runtimeRoot {
		t.Fatalf("consumers %v", f.consumers())
	}
}

// Every agent removed: the record keeps its root but no engine. Only Agent
// Chime's own <control>/runtime is prepared again; another root is left alone.
func TestClaudeEmptyRecordWithRoot(t *testing.T) {
	for name, tc := range map[string]struct {
		root  func(control string) string
		steps []string
	}{
		"shared runtime": {func(c string) string { return filepath.Join(c, "runtime") }, slices.Concat([]string{"prepare"}, claudeSteps, []string{"retire"})},
		"Codex folder":   {func(c string) string { return filepath.Join(filepath.Dir(c), "codex", "claude-notifications-go") }, claudeSteps},
	} {
		t.Run(name, func(t *testing.T) {
			f := newClaudeFake(t)
			if err := os.MkdirAll(filepath.Dir(f.e.ControlRoot), 0o700); err != nil {
				t.Fatal(err)
			}
			f.e.ControlRoot = canonical(t, f.e.ControlRoot) // the record holds canonical roots
			setuptest.Record(t, f.e.ControlRoot, tc.root(f.e.ControlRoot), nil)
			if _, err := f.setUp(); err != nil {
				t.Fatal(err)
			}
			f.want(tc.steps...)
		})
	}
}

// The network fails after the marketplace is added: the row shows claude's own
// last line, nothing else runs, the preparation stays and nothing of Claude Code
// is in the record. A second Set up carries on from there.
func TestClaudeFailsHalfway(t *testing.T) {
	f := newClaudeFake(t)
	f.fail["plugin install"] = "Installing claude-notifications-go@agent-chime…\nFailed to install plugin: network unreachable\n"
	if _, err := f.setUp(); err == nil || err.Error() != "Failed to install plugin: network unreachable" {
		t.Fatalf("Claude = %v", err)
	}
	f.want("prepare", "add", "install")
	if !slices.Equal(f.consumers(), []string{PreparationConsumerID}) {
		t.Fatalf("consumers %v", f.consumers())
	}
	f.fail = map[string]string{"plugin marketplace add": "Marketplace 'agent-chime' is already installed\n"}
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	f.want("add", "update", "install", "runtime", "lsregister", "config", "probe", "retire")
	if !slices.Equal(f.consumers(), []string{ClaudeConsumerID}) {
		t.Fatalf("consumers %v", f.consumers())
	}
	// Any other marketplace failure stops there; a failed update does not (it fails when already current).
	f.fail = map[string]string{"plugin marketplace add": "Error: git is not installed\n"}
	if _, err := f.setUp(); err == nil || err.Error() != "Error: git is not installed" {
		t.Fatalf("Claude = %v", err)
	}
	f.want("add")
	f.fail = map[string]string{"plugin marketplace add": "already declared", "plugin marketplace update": "up to date"}
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	f.want("add", "update", "upgrade", "runtime", "lsregister", "config", "probe")
	// claude itself not answering reads as plain words.
	f.fail = map[string]string{"plugin marketplace add": ""}
	if _, err := f.setUp(); err == nil || err.Error() != "Claude Code could not run." {
		t.Fatalf("Claude = %v", err)
	}
}

// Every claude run gets the app's PATH plus the folders of claude and of what
// it links to (an npm claude starts with #!/usr/bin/env node); the engine's get
// nothing added; install.sh gets the PATH and CN_PRODUCT=claude.
func TestClaudeRunEnvironment(t *testing.T) {
	f := newClaudeFake(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "lib", "cli.js")
	writeFile(t, target, "")
	f.e.Claude = filepath.Join(dir, "bin", "claude")
	if err := errors.Join(os.MkdirAll(filepath.Dir(f.e.Claude), 0o700), os.Symlink(target, f.e.Claude)); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	path := "PATH=/usr/bin:/bin:" + filepath.Join(dir, "bin") + ":" + filepath.Dir(resolved)
	f.version = "2.0.1" // so install.sh runs too
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	for i, c := range f.calls {
		want := []string(nil)
		switch c[0] {
		case f.e.Claude:
			want = []string{path}
		case "/bin/bash":
			want = []string{path, "CN_PRODUCT=claude"}
		}
		if !slices.Equal(f.envs[i], want) {
			t.Errorf("%q: env %q, want %q", c, f.envs[i], want)
		}
	}
	// No PATH of its own: no empty entry, which would mean the working folder.
	f.e.Claude = "/opt/x/claude"
	t.Setenv("PATH", "")
	f.calls, f.envs = nil, nil
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.envs[0], []string{"PATH=/opt/x"}) {
		t.Fatalf("env %q", f.envs[0])
	}
}

// Listed already: plugin update. A plugin whose version is not the bundle's
// gets its own installer, which downloads that version.
func TestClaudeUpdateAndInstallScript(t *testing.T) {
	f := newClaudeFake(t)
	setuptest.Record(t, f.e.ControlRoot, filepath.Join(f.e.ControlRoot, "runtime"), map[string]installruntime.Consumer{"gemini-notifications": {}})
	f.install()
	f.version = "2.0.1"
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	f.want("add", "upgrade", "script", "config", "probe")
	// An unreadable version is not the bundle's either.
	if err := os.Remove(filepath.Join(f.plugin, ".claude-plugin", "plugin.json")); err != nil {
		t.Fatal(err)
	}
	f.version = ""
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	f.want("add", "upgrade", "script", "config", "probe")
	// install.sh failing is its own last line.
	f.fail = map[string]string{filepath.Join(f.plugin, "bin", "install.sh"): "Downloading…\nChecksum mismatch\n"}
	if _, err := f.setUp(); err == nil || err.Error() != "Checksum mismatch" {
		t.Fatalf("Claude = %v", err)
	}
	f.want("add", "upgrade", "script")
}

// The runtime step's helper registration failing is not fatal, as in install.sh;
// the runtime step failing is, with the engine's own words.
func TestClaudeRuntimeStep(t *testing.T) {
	f := newClaudeFake(t)
	f.fail["-f"] = "lsregister: failed\n"
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	f.want(slices.Concat([]string{"prepare"}, claudeSteps, []string{"retire"})...)
	f.fail = map[string]string{"internal-install-runtime --stage " + filepath.Join(f.e.Bundle, "bin") + " --target " + filepath.Join(f.plugin, "bin"): "internal-install-runtime: native reader refused\n"}
	if _, err := f.setUp(); err == nil || err.Error() != "native reader refused" {
		t.Fatalf("Claude = %v", err)
	}
	f.want("add", "upgrade", "runtime")
}

// Each check after the runtime step; a failed one keeps the preparation.
func TestClaudeVerifyFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(f *claudeFake)
		want   string
	}{
		"not listed":  {func(f *claudeFake) { f.unlisted = true }, "Claude Code did not install Agent Chime's plugin."},
		"not enabled": {func(f *claudeFake) { f.enabled = false }, "Agent Chime's plugin is installed but not enabled in Claude Code."},
		"probe":       {func(f *claudeFake) { f.probe = "agent-notifications 1" }, "Agent Chime's engine in Claude Code's plugin folder did not answer."},
		"probe fails": {func(f *claudeFake) { f.fail["test-notification"] = "" }, "Agent Chime's engine in Claude Code's plugin folder did not answer."},
	} {
		t.Run(name, func(t *testing.T) {
			f := newClaudeFake(t)
			tc.change(f)
			if _, err := f.setUp(); err == nil || err.Error() != tc.want {
				t.Fatalf("Claude = %v", err)
			}
			if slices.ContainsFunc(f.calls, func(c []string) bool { return slices.Equal(c, f.step("retire")) }) {
				t.Fatal("the preparation was retired")
			}
			if !slices.Contains(f.consumers(), PreparationConsumerID) {
				t.Fatalf("consumers %v", f.consumers())
			}
		})
	}
}

func (f *claudeFake) remove() error { return RemoveClaude(context.Background(), f.run, f.e) }

// Remove: the record's Claude Code entry first, by the record's own root, then
// the plugin and the marketplace. "Not installed" answers count as done.
func TestRemoveClaude(t *testing.T) {
	f := newClaudeFake(t)
	runtimeRoot := filepath.Join(f.e.ControlRoot, "runtime")
	record := map[string]installruntime.Consumer{ClaudeConsumerID: {RuntimeRoot: f.plugin}, "gemini-notifications": {}}
	setuptest.Record(t, f.e.ControlRoot, runtimeRoot, record)
	if err := f.remove(); err != nil {
		t.Fatal(err)
	}
	f.want("unhook", "uninstall", "unlist")
	if !slices.Equal(f.consumers(), []string{"gemini-notifications"}) {
		t.Fatalf("consumers %v", f.consumers())
	}
	f.fail = map[string]string{"plugin uninstall": `Plugin "claude-notifications-go@agent-chime" is not installed` + "\n", "plugin marketplace remove": "Marketplace 'agent-chime' not found\n"}
	if err := f.remove(); err != nil {
		t.Fatal(err)
	}
	f.want("uninstall", "unlist")
	f.fail = map[string]string{"plugin uninstall": "Error: permission denied\n"}
	if err := f.remove(); err == nil || err.Error() != "Error: permission denied" {
		t.Fatalf("RemoveClaude = %v", err)
	}
	f.want("uninstall")
	// The runtime removal failing stops there, in the engine's words.
	setuptest.Record(t, f.e.ControlRoot, runtimeRoot, record)
	f.fail = map[string]string{"internal-install-runtime --remove": "internal-install-runtime: staged fingerprint changed\n"}
	if err := f.remove(); err == nil || err.Error() != "staged fingerprint changed" {
		t.Fatalf("RemoveClaude = %v", err)
	}
	f.want("unhook")
}

// The original installed after ours: Remove takes only Agent Chime's own
// setup. A Claude Code entry outside Agent Chime's marketplace folder is the
// original's and is never touched; nor is anything of its plugin or marketplace.
func TestRemoveClaudeLeavesTheOriginal(t *testing.T) {
	f := newClaudeFake(t)
	theirs := filepath.Join(f.e.ClaudeDir, "plugins", "cache", "claude-notifications-go", "claude-notifications-go", "1.51.6")
	setuptest.Record(t, f.e.ControlRoot, theirs, map[string]installruntime.Consumer{ClaudeConsumerID: {RuntimeRoot: theirs}})
	if err := f.remove(); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if strings.Contains(strings.Join(c, " "), "@claude-notifications-go") || slices.Contains(c, "claude-notifications-go") {
			t.Fatalf("ran %q", c)
		}
	}
	f.want("uninstall", "unlist")
	if !slices.Equal(f.consumers(), []string{ClaudeConsumerID}) {
		t.Fatalf("consumers %v", f.consumers())
	}
}

func TestFindClaude(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the app sets up Claude Code on macOS only")
	}
	t.Setenv("PATH", "rel:/a:/b")
	var looked []string
	found := map[string]bool{}
	exists := func(p string) bool { looked = append(looked, p); return found[p] }
	// The app's own PATH (absolute folders only), then where installers put claude; never a login shell.
	order := []string{"/a/claude", "/b/claude", "/h/.local/bin/claude", "/h/.claude/local/claude", "/opt/homebrew/bin/claude", "/usr/local/bin/claude"}
	if got, err := FindClaude(nil, "/h", exists); got != "" || err == nil || err.Error() != "Claude Code's command was not found. Open Claude Code once from Terminal, then press Set up again." || !errors.Is(err, ErrClaudeNotFound) {
		t.Fatalf("FindClaude = %q, %v", got, err)
	}
	if !slices.Equal(looked, order) {
		t.Fatalf("looked in %q", looked)
	}
	for i := len(order) - 1; i >= 0; i-- {
		found[order[i]] = true
		if got, err := FindClaude(nil, "/h", exists); got != order[i] || err != nil {
			t.Fatalf("FindClaude = %q, %v; want %s", got, err, order[i])
		}
	}
}

// The fail-safe: OpenCode or Gemini CLI running from Claude Code's plugin
// folder (a Mac set up the old way), or only the record rooted there (our
// plugin installed from Terminal first).
func TestClaudeEngineRefusal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the app sets up Claude Code on macOS only")
	}
	dir := t.TempDir()
	cache := filepath.Join(dir, "plugins", "cache", "agent-chime", "claude-notifications-go", "2.0.0")
	other := filepath.Join(dir, "plugins", "cache-other")
	type c = installruntime.Consumer
	for name, tc := range map[string]struct {
		l    installruntime.Ledger
		want string
	}{
		"nothing":                       {installruntime.Ledger{}, ""},
		"record root in the cache":      {installruntime.Ledger{RuntimeRoot: cache, Consumers: map[string]c{"claude-hooks": {RuntimeRoot: cache}}}, SetUpFromTerminal},
		"record root and Gemini CLI":    {installruntime.Ledger{RuntimeRoot: cache, Consumers: map[string]c{"gemini-notifications": {RuntimeRoot: cache}}}, SharedEngine},
		"OpenCode's root in it":         {installruntime.Ledger{Consumers: map[string]c{"opencode-notifications": {RuntimeRoot: cache}}}, SharedEngine},
		"Gemini CLI's command in it":    {installruntime.Ledger{Consumers: map[string]c{"gemini-notifications": {Commands: []string{filepath.Join(cache, "e")}}}}, SharedEngine},
		"OpenCode elsewhere, root here": {installruntime.Ledger{RuntimeRoot: cache, Consumers: map[string]c{"opencode-notifications": {RuntimeRoot: other}}}, SetUpFromTerminal},
		"only Claude Code in it":        {installruntime.Ledger{RuntimeRoot: "/c/runtime", Consumers: map[string]c{"claude-hooks": {RuntimeRoot: cache}}}, ""},
		"a folder that only starts so":  {installruntime.Ledger{RuntimeRoot: other, Consumers: map[string]c{"gemini-notifications": {Commands: []string{"rel/plugins/cache/x"}}}}, ""},
	} {
		if got := ClaudeEngineRefusal(tc.l, dir); got != tc.want {
			t.Errorf("%s: %q", name, got)
		}
	}
	for root, want := range map[string]bool{
		cache: true, "": false, filepath.Join(dir, "plugins", "cache", "claude-notifications-go", "claude-notifications-go", "1.51.6"): false,
		filepath.Join(dir, "plugins", "cache", "agent-chime-x", "y"): false, filepath.Join(dir, "plugins", "cache", "agent-chime"): false,
	} {
		if got := OurClaudeRoot(root, dir); got != want {
			t.Errorf("OurClaudeRoot(%s) = %v", root, got)
		}
	}
}
