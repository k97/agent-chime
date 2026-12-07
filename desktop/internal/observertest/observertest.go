// Package observertest registers observer agents in temp dirs, for tests only.
// Nothing it installs is ever executed.
package observertest

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/internal/agentnotify/portable"
	"github.com/777genius/agent-notifications/internal/desktopinstall"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/observerpolicy"
	"github.com/777genius/agent-notifications/internal/opencodeinstall"
)

// OpenCode installs the OpenCode consumer with a fake linux/amd64 engine, so no
// macOS native step runs. Without desktop it allows webhooks only.
func OpenCode(t testing.TB, desktop bool) (controlRoot string) {
	t.Helper()
	_, base := setup(t)
	controlRoot = filepath.Join(base, "control")
	if err := OpenCodeAt(t, controlRoot, filepath.Join(base, "runtime"), desktop); err != nil {
		t.Fatal(err)
	}
	return controlRoot
}

// OpenCodeAt is OpenCode into a given control and runtime root, returning the
// installer's error.
func OpenCodeAt(t testing.TB, controlRoot, runtimeRoot string, desktop bool) error {
	t.Helper()
	ctx, base := setup(t)
	source := filepath.Join(base, "source-binary")
	elf := make([]byte, 128)
	copy(elf, "\x7fELF\x02\x01")
	binary.LittleEndian.PutUint16(elf[18:20], 62) // EM_X86_64
	write(t, source, append(elf, installruntime.WriterProtocolMarker+installruntime.OpenCodeWriterProtocolMarker...), 0o700)
	return opencodeinstall.Apply(ctx, opencodeinstall.Request{
		Action: opencodeinstall.Install, ControlRoot: controlRoot, RuntimeRoot: runtimeRoot,
		BinarySource: source, HomeDir: filepath.Join(base, "home"), Desktop: desktop, Webhook: !desktop,
		GOOS: "linux", GOARCH: "amd64", Renderer: renderer{},
	})
}

type renderer struct{}

func (renderer) RenderRegistration(executable, controlRoot, origin string) ([]byte, error) {
	return json.Marshal([]string{executable, controlRoot, origin})
}

// Cursor registers one Cursor profile whose settings are in config.
func Cursor(t testing.TB, desktop bool) (controlRoot, config string) {
	t.Helper()
	b := sibling(t, portable.Cursor)
	write(t, b.GlobalConfig, []byte(`{"schemaVersion":2,"agents":{"cursor":{"notifications":{"desktop":{"enabled":true}}}}}`), 0o600)
	CursorProfile(t, b, desktop)
	return b.ControlRoot, b.GlobalConfig
}

// CursorProfile commits one Cursor binding into an install made by Cursor, with
// the desktop choice. The choice is shared by every profile.
func CursorProfile(t testing.TB, b portable.Binding, desktop bool) {
	t.Helper()
	patch, err := observerpolicy.CursorRoute(desktop, false)
	if err != nil {
		t.Fatal(err)
	}
	profile(t, b, patch)
}

// Pi registers one Pi binding whose settings file is config, which is not created.
func Pi(t testing.TB, desktop bool) (controlRoot, config string) {
	t.Helper()
	b := sibling(t, portable.Pi)
	PiProfile(t, b, desktop)
	return b.ControlRoot, b.GlobalConfig
}

// PiProfile commits one Pi binding into an install made by Pi, as CursorProfile does.
func PiProfile(t testing.TB, b portable.Binding, desktop bool) {
	t.Helper()
	profile(t, b, route(t, observerpolicy.PiChannelKey, desktop))
}

// Qoder registers the Qoder consumer with the given commands, two in a real install.
func Qoder(t testing.TB, desktop bool, commands ...string) (controlRoot, runtimeRoot string) {
	t.Helper()
	b := sibling(t, portable.Pi) // only its roots and owner are used
	commit(t, b, "qoder-notifications", installruntime.Consumer{Registration: "receipt", Commands: commands},
		route(t, "qoderNotifications", desktop))
	return b.ControlRoot, b.RuntimeRoot
}

// Gemini registers the Gemini consumer with route as the policy route object
// ("" leaves it unset) and any number of commands (a real install has several).
func Gemini(t testing.TB, route string, commands ...string) (controlRoot, runtimeRoot string) {
	t.Helper()
	return observer(t, desktopinstall.GeminiConsumerID, route, commands)
}

// Antigravity registers the Antigravity consumer, as Gemini does.
func Antigravity(t testing.TB, route string, commands ...string) (controlRoot, runtimeRoot string) {
	t.Helper()
	return observer(t, desktopinstall.AntigravityConsumerID, route, commands)
}

func observer(t testing.TB, id, route string, commands []string) (controlRoot, runtimeRoot string) {
	t.Helper()
	b := sibling(t, portable.Pi) // only its roots and owner are used
	var patch map[string]json.RawMessage
	if route != "" {
		patch = map[string]json.RawMessage{"route": json.RawMessage(route)}
	}
	commit(t, b, id, installruntime.Consumer{Registration: "receipt", Commands: commands}, patch)
	return b.ControlRoot, b.RuntimeRoot
}

// sibling starts an install where another agent owns the primary, and returns an
// uncommitted binding for it whose settings file does not exist yet.
func sibling(t testing.TB, integration portable.Integration) portable.Binding {
	t.Helper()
	ctx, base := setup(t)
	controlRoot, runtimeRoot := filepath.Join(base, "control"), filepath.Join(base, "runtime")
	if err := os.MkdirAll(runtimeRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	ledger, err := installruntime.Commit(ctx, installruntime.Request{ControlRoot: controlRoot, RuntimeRoot: runtimeRoot,
		Owner: "existing-installer", ConsumerID: "sibling", Consumer: installruntime.Consumer{Registration: "accepted-peer"},
		Files: []installruntime.File{{Path: filepath.Join(runtimeRoot, "primary"), Data: []byte("TEST, never executed"), Mode: 0o700}}})
	if err != nil {
		t.Fatal(err)
	}
	return portable.Binding{Version: 1, Integration: integration, InstallationID: "test-installation",
		BindingID: "test-binding", ScopeID: "user", ComponentID: ledger.ID, Owner: ledger.Owner,
		ScopeRoot: filepath.Join(base, "profile"), DataRoot: filepath.Join(base, "data"), ControlRoot: controlRoot,
		GlobalConfig: filepath.Join(base, "global.json"), RuntimeRoot: ledger.RuntimeRoot, Primary: "primary"}
}

func route(t testing.TB, key string, desktop bool) map[string]json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(map[string]any{key: map[string]bool{"desktop": desktop, "webhook": false}})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]json.RawMessage{"route": raw}
}

func profile(t testing.TB, b portable.Binding, patch map[string]json.RawMessage) {
	t.Helper()
	key, consumer, _, err := b.Registration()
	if err != nil {
		t.Fatal(err)
	}
	commit(t, b, key, consumer, patch)
}

func commit(t testing.TB, b portable.Binding, key string, consumer installruntime.Consumer, patch map[string]json.RawMessage) {
	t.Helper()
	ctx := deadline(t)
	s, err := installruntime.ReadPolicySnapshot(ctx, b.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	_, err = installruntime.Commit(ctx, installruntime.Request{ControlRoot: b.ControlRoot, RuntimeRoot: b.RuntimeRoot,
		Owner: b.Owner, ConsumerID: key, Consumer: consumer,
		ExpectedGeneration: &s.Installation.Ledger.Generation, ExpectedPolicy: &s.Preimage, PolicyFields: patch})
	if err != nil {
		t.Fatal(err)
	}
}

// setup returns a bounded context and an empty temp dir without symlinks in its path.
func setup(t testing.TB) (context.Context, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fixtures need executable file modes and private directories as on Unix")
	}
	base, err := installruntime.PhysicalPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return deadline(t), base
}

// deadline is needed because the installation locks refuse a context without one.
func deadline(t testing.TB) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func write(t testing.TB, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}
