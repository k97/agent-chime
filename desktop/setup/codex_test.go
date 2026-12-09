package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/desktop/internal/observertest"
	"github.com/777genius/agent-notifications/desktop/internal/setuptest"
	"github.com/777genius/agent-notifications/internal/antigravityinstall"
	"github.com/777genius/agent-notifications/internal/codexsetup"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/desktopinstall"
	"github.com/777genius/agent-notifications/internal/geminiinstall"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/testenv"
)

// A hooks.json the user wrote for another tool: input, not an install layout.
const foreignHooks = `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo foreign","timeout":5}]}]}}`
const foreignHandler = `{"type":"command","command":"echo foreign","timeout":5}`

var events = []string{"PreToolUse", "Stop", "SubagentStop", "PermissionRequest"}

// testEnv isolates the process environment and returns temp paths for setup.
func testEnv(t *testing.T) Env {
	t.Helper()
	testenv.Set(t, t.TempDir())
	base := canonical(t, t.TempDir())
	bundle := setuptest.Bundle(t)
	return Env{Bundle: bundle, CodexHome: filepath.Join(base, "codex"), ControlRoot: filepath.Join(base, "control"),
		Engine: filepath.Join(bundle, "bin", "claude-notifications-"+runtime.GOOS+"-"+runtime.GOARCH)}
}

// noEngine fails every engine run: the bundle's engine is a stub.
func noEngine(context.Context, string, []string, ...string) (string, error) {
	return "", errors.New("no engine runs in tests")
}

func canonical(t *testing.T, path string) string {
	t.Helper()
	path, err := installruntime.CanonicalPath(path)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func setUp(t *testing.T, e Env) Report {
	t.Helper()
	r, err := Codex(context.Background(), setuptest.Prepare(noEngine), e)
	if err != nil {
		t.Fatal(err)
	}
	if r.SettingsProblem != "" {
		t.Fatalf("settings problem: %s", r.SettingsProblem)
	}
	return r
}

// record reads the shared record and checks that nothing was staged for macOS.
func record(t *testing.T, control string) installruntime.Ledger {
	t.Helper()
	l, _, err := installruntime.ReadOwnership(control)
	if err != nil {
		t.Fatal(err)
	}
	if l.Native != nil {
		t.Fatalf("a native helper was staged: %+v", l.Native)
	}
	return l
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// handlers returns, per event, our handler count and the compacted foreign handlers.
func handlers(t *testing.T, home string) (ours map[string]int, foreign []string) {
	t.Helper()
	var file struct {
		Hooks map[string][]struct{ Hooks []json.RawMessage }
	}
	if err := json.Unmarshal(readFile(t, filepath.Join(home, "hooks.json")), &file); err != nil {
		t.Fatal(err)
	}
	ours = map[string]int{}
	for event, groups := range file.Hooks {
		posix, _ := codexsetup.HookCommands(filepath.Join(home, codexsetup.InstallDirName), event)
		for _, g := range groups {
			for _, raw := range g.Hooks {
				var h struct{ Command string }
				_ = json.Unmarshal(raw, &h)
				if h.Command == posix {
					ours[event]++
					continue
				}
				var b bytes.Buffer
				if err := json.Compact(&b, raw); err != nil {
					t.Fatal(err)
				}
				foreign = append(foreign, b.String())
			}
		}
	}
	return ours, foreign
}

func onePerEvent(t *testing.T, ours map[string]int) {
	t.Helper()
	for _, event := range events {
		if ours[event] != 1 {
			t.Errorf("%s has %d handlers of ours, want 1", event, ours[event])
		}
	}
}

func backups(t *testing.T, home string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(home, "hooks.json.backup-*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func settingsPath(t *testing.T) string {
	t.Helper()
	s, err := config.Resolve(config.SnapshotEnv())
	if err != nil {
		t.Fatal(err)
	}
	return s.Path
}

func TestCodexSetUpOnEmptyHome(t *testing.T) {
	e := testEnv(t)
	setUp(t, e)
	if !codexsetup.HasManagedHooks(e.CodexHome) {
		t.Fatal("no managed hooks")
	}
	engine, err := filepath.EvalSymlinks(filepath.Join(e.CodexHome, codexsetup.InstallDirName, "bin", "claude-notifications"))
	if err != nil {
		t.Fatal(err)
	}
	stub, _ := filepath.Glob(filepath.Join(e.Bundle, "bin", "claude-notifications-*"))
	if len(stub) != 1 || !bytes.Equal(readFile(t, engine), readFile(t, stub[0])) {
		t.Fatalf("engine %s is not the bundle's stub %v", engine, stub)
	}
	settings := settingsPath(t)
	if _, err := os.Stat(settings); err != nil {
		t.Fatalf("settings file not created: %v", err)
	}
	if home := canonical(t, os.Getenv("HOME")); !strings.HasPrefix(canonical(t, settings), home+string(filepath.Separator)) {
		t.Fatalf("settings file %s is outside the temp home %s", settings, home)
	}
	record(t, e.ControlRoot)
}

// Readers of the record (the engine's configure step, the portable engine
// lookup) find the engine under its runtime root, so the shared runtime holds
// one. Codex keeps its own folder as its consumer's root.
func TestCodexSetUpRecordsSharedRuntimeRoot(t *testing.T) {
	e := testEnv(t)
	r := setUp(t, e)
	l := record(t, e.ControlRoot)
	if want := canonical(t, filepath.Join(e.ControlRoot, "runtime")); l.RuntimeRoot != want {
		t.Fatalf("record runtime root %s, want %s", l.RuntimeRoot, want)
	}
	if _, err := installruntime.OwnedNotificationCommand(l, l.RuntimeRoot); err != nil {
		t.Fatalf("no engine under the record's runtime root: %v", err)
	}
	if consumer := l.Consumers["codex:"+r.HooksPath].RuntimeRoot; consumer != canonical(t, filepath.Join(e.CodexHome, codexsetup.InstallDirName)) {
		t.Fatalf("Codex consumer root %s", consumer)
	}
	if _, ok := l.Consumers[PreparationConsumerID]; ok {
		t.Fatal("the preparation entry was not retired")
	}
}

func TestCodexSetUpKeepsForeignHooks(t *testing.T) {
	e := testEnv(t)
	writeFile(t, filepath.Join(e.CodexHome, "hooks.json"), foreignHooks)
	r := setUp(t, e)
	found := backups(t, e.CodexHome)
	if len(found) != 1 || r.BackupPath != found[0] || string(readFile(t, found[0])) != foreignHooks {
		t.Fatalf("backups %v, report %q", found, r.BackupPath)
	}
	setUp(t, e)
	ours, foreign := handlers(t, e.CodexHome)
	onePerEvent(t, ours)
	if len(foreign) != 1 || foreign[0] != foreignHandler {
		t.Fatalf("foreign handlers %v", foreign)
	}
}

func TestCodexSetUpRefusesInvalidHooksFile(t *testing.T) {
	e := testEnv(t)
	hooks := filepath.Join(e.CodexHome, "hooks.json")
	writeFile(t, hooks, "{not json")
	if _, err := Codex(context.Background(), setuptest.Prepare(noEngine), e); err == nil {
		t.Fatal("setup accepted an invalid hooks.json")
	}
	if string(readFile(t, hooks)) != "{not json" {
		t.Fatal("hooks.json changed")
	}
}

func TestCodexSetUpLeavesNoBundlePath(t *testing.T) {
	e := testEnv(t)
	setUp(t, e)
	paths := []string{e.Bundle, canonical(t, e.Bundle)}
	for _, root := range []string{e.CodexHome, e.ControlRoot, settingsPath(t)} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			var data []byte
			switch {
			case d.Type()&fs.ModeSymlink != 0:
				target, err := os.Readlink(path)
				if err != nil {
					return err
				}
				data = []byte(target)
			case d.Type().IsRegular():
				data = readFile(t, path)
			default:
				return nil
			}
			for _, p := range paths {
				if bytes.Contains(data, []byte(p)) {
					t.Errorf("%s names the bundle path %s", path, p)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestCodexSetUpReportsSettingsProblem(t *testing.T) {
	e := testEnv(t)
	// The engine refuses to create settings in a folder anyone can write to.
	public := filepath.Join(t.TempDir(), "public")
	if err := os.Mkdir(public, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(public, 0o777); err != nil {
		t.Fatal(err)
	}
	t.Setenv(config.OverrideEnv, filepath.Join(public, "config.json"))
	r, err := Codex(context.Background(), setuptest.Prepare(noEngine), e)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(r.SettingsProblem, "Notification settings could not be set up. Open the settings file from Preferences to check it. (Config") || !codexsetup.HasManagedHooks(e.CodexHome) {
		t.Fatalf("settings problem %q, hooks registered %v", r.SettingsProblem, codexsetup.HasManagedHooks(e.CodexHome))
	}
}

func TestCodexSetUpAfterOpenCode(t *testing.T) {
	e := testEnv(t)
	e.ControlRoot = observertest.OpenCode(t, false)
	before := record(t, e.ControlRoot).RuntimeRoot
	r := setUp(t, e)
	l := record(t, e.ControlRoot)
	if l.RuntimeRoot != before {
		t.Errorf("runtime root changed from %s to %s", before, l.RuntimeRoot)
	}
	for _, id := range []string{desktopinstall.OpenCodeConsumerID, "codex:" + r.HooksPath} {
		if _, ok := l.Consumers[id]; !ok {
			t.Errorf("consumer %s missing from %v", id, l.Consumers)
		}
	}
}

func TestOpenCodeAfterCodex(t *testing.T) {
	e := testEnv(t)
	r := setUp(t, e)
	before := record(t, e.ControlRoot).RuntimeRoot
	// An empty runtime root makes OpenCode adopt the recorded one.
	if err := observertest.OpenCodeAt(t, e.ControlRoot, "", false); err != nil {
		t.Fatalf("OpenCode after Codex: %v", err)
	}
	l := record(t, e.ControlRoot)
	if l.RuntimeRoot != before {
		t.Errorf("runtime root changed from %s to %s", before, l.RuntimeRoot)
	}
	for _, id := range []string{desktopinstall.OpenCodeConsumerID, "codex:" + r.HooksPath} {
		if _, ok := l.Consumers[id]; !ok {
			t.Errorf("consumer %s missing from %v", id, l.Consumers)
		}
	}
}

func TestCodexSetUpOverExistingCopy(t *testing.T) {
	e := testEnv(t)
	setUp(t, e)
	e.Bundle = setuptest.Bundle(t)
	stub, _ := filepath.Glob(filepath.Join(e.Bundle, "bin", "claude-notifications-*"))
	if len(stub) != 1 {
		t.Fatalf("stub %v", stub)
	}
	if err := os.WriteFile(stub[0], append(readFile(t, stub[0]), "# second bundle\n"...), 0o755); err != nil {
		t.Fatal(err)
	}
	setUp(t, e)
	installed := readFile(t, filepath.Join(e.CodexHome, codexsetup.InstallDirName, "bin", filepath.Base(stub[0])))
	if !bytes.Equal(installed, readFile(t, stub[0])) {
		t.Fatal("the second bundle did not replace the first")
	}
	ours, _ := handlers(t, e.CodexHome)
	onePerEvent(t, ours)
}

func TestCodexSetUpLegacySettings(t *testing.T) {
	e := testEnv(t)
	// Settings an earlier version kept beside Claude Code force an import.
	writeFile(t, filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "claude-notifications-go", "config.json"),
		`{"notifications":{"desktop":{"enabled":false}}}`)
	hooks := filepath.Join(e.CodexHome, "hooks.json")
	writeFile(t, hooks, foreignHooks)
	_, err := Codex(context.Background(), setuptest.Prepare(noEngine), e)
	if err == nil {
		t.Fatal("setup ignored legacy settings")
	}
	var ce *config.Error
	if !errors.As(err, &ce) || ce.Code != config.ConfigLegacyImportRequired {
		t.Fatalf("not a legacy import refusal: %v", err)
	}
	if strings.Contains(err.Error(), string(config.ConfigLegacyImportRequired)) {
		t.Errorf("error is not in plain words: %v", err)
	}
	if string(readFile(t, hooks)) != foreignHooks || len(backups(t, e.CodexHome)) != 0 {
		t.Fatal("hooks.json was touched")
	}
}

func TestCodexRemove(t *testing.T) {
	e := testEnv(t)
	writeFile(t, filepath.Join(e.CodexHome, "hooks.json"), foreignHooks)
	setUp(t, e)
	settings := settingsPath(t)
	if err := RemoveCodex(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if codexsetup.HasManagedHooks(e.CodexHome) {
		t.Fatal("hooks left after removal")
	}
	if _, foreign := handlers(t, e.CodexHome); len(foreign) != 1 || foreign[0] != foreignHandler {
		t.Fatalf("foreign handlers %v", foreign)
	}
	if _, err := os.Stat(settings); err != nil {
		t.Fatalf("settings file removed: %v", err)
	}
}

func TestCodexRemoveUnknownInstall(t *testing.T) {
	e := testEnv(t)
	setUp(t, e)
	e.ControlRoot = filepath.Join(filepath.Dir(e.ControlRoot), "other-control")
	if err := RemoveCodex(context.Background(), e); err == nil {
		t.Fatal("removal reported success for hooks the record does not know")
	}
	if !codexsetup.HasManagedHooks(e.CodexHome) {
		t.Fatal("hooks removed without a record")
	}
}

// Picker order on a fresh profile: Codex first, then the agents that run the
// engine from the record's runtime root. None may run it from the Codex copy,
// which removing Codex, Codex itself or the uninstaller can delete.
func TestEngineAgentsAfterCodexStayOutOfCodexFolder(t *testing.T) {
	e := testEnv(t)
	if _, err := Codex(context.Background(), setuptest.Prepare(noEngine), e); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	base := canonical(t, t.TempDir())
	// A copy of this test binary passes the installers' header and writer checks; nothing runs it.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(base, "engine")
	writeFile(t, binary, string(readFile(t, self)))
	if err := os.Chmod(binary, 0o700); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	writeFile(t, filepath.Join(home, ".gemini", "settings.json"), "{}")
	// An empty runtime root adopts the record's, as the app's setup does once one is recorded.
	if err := observertest.OpenCodeAt(t, e.ControlRoot, "", false); err != nil {
		t.Fatalf("OpenCode: %v", err)
	}
	if err := geminiinstall.Apply(ctx, geminiinstall.Request{Action: geminiinstall.Install, ControlRoot: e.ControlRoot, BinarySource: binary,
		HomeDir: home, Webhook: true, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}); err != nil {
		t.Fatalf("Gemini CLI: %v", err)
	}
	if err := antigravityinstall.Apply(ctx, antigravityinstall.Request{Action: antigravityinstall.Install, ControlRoot: e.ControlRoot, BinarySource: binary,
		HomeDir: home, Webhook: true, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}); err != nil {
		t.Fatalf("Antigravity: %v", err)
	}
	codexCopy := canonical(t, filepath.Join(e.CodexHome, codexsetup.InstallDirName))
	l := record(t, e.ControlRoot)
	for _, id := range []string{desktopinstall.OpenCodeConsumerID, desktopinstall.GeminiConsumerID, desktopinstall.AntigravityConsumerID} {
		c, ok := l.Consumers[id]
		if !ok || len(c.Commands) == 0 {
			t.Fatalf("consumer %s missing from %v", id, l.Consumers)
		}
		if engine := canonical(t, c.Commands[0]); strings.HasPrefix(engine, codexCopy+string(filepath.Separator)) {
			t.Errorf("%s runs the engine from the Codex copy: %s", id, engine)
		}
	}
}

// Removing the last agent deletes the runtime's files but keeps its root in
// the record; setting Codex up again puts the engine back there.
func TestCodexSetUpAgainAfterRemoveRefillsSharedRuntime(t *testing.T) {
	e := testEnv(t)
	setUp(t, e)
	if err := RemoveCodex(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	setUp(t, e)
	l := record(t, e.ControlRoot)
	if want := canonical(t, filepath.Join(e.ControlRoot, "runtime")); l.RuntimeRoot != want {
		t.Fatalf("record runtime root %s, want %s", l.RuntimeRoot, want)
	}
	if _, err := installruntime.OwnedNotificationCommand(l, l.RuntimeRoot); err != nil {
		t.Fatalf("no engine under the record's runtime root: %v", err)
	}
}
