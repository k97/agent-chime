package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/desktop/internal/observertest"
	"github.com/777genius/agent-notifications/internal/agentnotify/portable"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/testenv"
)

// observed returns the only observer under root.
func observed(t *testing.T, root string) Observer {
	t.Helper()
	got, err := Observers(t.Context(), "linux", "amd64", root)
	if err != nil || len(got) != 1 {
		t.Fatalf("Observers = %+v, %v", got, err)
	}
	return got[0]
}

func TestObserversListOnlyWhatIsRegistered(t *testing.T) {
	got, err := Observers(t.Context(), "linux", "amd64", filepath.Join(t.TempDir(), "none"))
	if err != nil || got == nil || len(got) != 0 { // not nil: the frontend reads it as a list
		t.Fatalf("missing control root: %#v, %v", got, err)
	}
	root := observertest.OpenCode(t, true)
	o := observed(t, root)
	if o.Agent != "opencode" || o.State != ObserverManaged || o.Reason != "" || o.ControlRoot != root ||
		!strings.HasSuffix(o.Binary, "claude-notifications-linux-amd64") || o.Binary != filepath.Join(o.RuntimeRoot, "claude-notifications-linux-amd64") ||
		o.Config != filepath.Join(root, "agent-notifications.json") {
		t.Fatalf("observer = %+v", o)
	}
}

func TestOpenCodeWithoutDesktopConsent(t *testing.T) {
	o := observed(t, observertest.OpenCode(t, false))
	want := "Desktop notifications weren't allowed when OpenCode was set up. Run its setup again with desktop allowed."
	if o.State != ObserverNoConsent || o.Reason != want || o.Binary == "" {
		t.Fatalf("observer = %+v", o)
	}
}

func TestOpenCodeBinaryRefusals(t *testing.T) {
	for name, tamper := range map[string]func(*testing.T, string){
		"changed": func(t *testing.T, bin string) {
			data, err := os.ReadFile(bin)
			if err != nil {
				t.Fatal(err)
			}
			write(t, bin, append(data, 'x'))
		},
		"symlink to a copy": func(t *testing.T, bin string) {
			data, err := os.ReadFile(bin)
			if err != nil {
				t.Fatal(err)
			}
			copied := bin + ".copy"
			write(t, copied, data)
			if err := errors.Join(os.Remove(bin), os.Symlink(copied, bin)); err != nil {
				t.Fatal(err)
			}
		},
		"deleted": func(t *testing.T, bin string) {
			if err := os.Remove(bin); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := observertest.OpenCode(t, true)
			tamper(t, observed(t, root).Binary)
			o := observed(t, root)
			want := "OpenCode is registered but its installation doesn't check out. Run its setup again."
			if o.Agent != "opencode" || o.State != ObserverDamaged || o.Reason != want || o.Binary != "" {
				t.Fatalf("observer = %+v", o)
			}
			calls := 0
			run := func(context.Context, string, []byte, ...string) (string, string, error) {
				calls++
				return "", "", nil
			}
			if _, _, err := o.Run(t.Context(), run, nil, "config", "inspect"); err == nil || calls != 0 {
				t.Fatalf("Run: err %v, %d calls", err, calls)
			}
		})
	}
}

func TestObserversRefuseAPublicControlRoot(t *testing.T) {
	root := observertest.OpenCode(t, true)
	if err := os.Chmod(root, 0o777); err != nil {
		t.Fatal(err)
	}
	got, err := Observers(t.Context(), "linux", "amd64", root)
	if err == nil || len(got) != 0 {
		t.Fatalf("Observers = %+v, %v", got, err)
	}
}

func TestCursorObserver(t *testing.T) {
	root, config := observertest.Cursor(t, true)
	o := observed(t, root)
	if o.Agent != "cursor" || o.State != ObserverManaged || o.Reason != "" || o.ControlRoot != root ||
		o.Config != config || o.RuntimeRoot == "" || o.Binary != "" {
		t.Fatalf("observer = %+v", o)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	want := "Cursor CLI is registered but its installation doesn't check out. Run its setup again."
	if o = observed(t, root); o.State != ObserverDamaged || o.Reason != want {
		t.Fatalf("without its file: %+v", o)
	}

	root, _ = observertest.Cursor(t, false)
	want = "Desktop notifications weren't allowed when Cursor CLI was set up. Run its setup again with desktop allowed."
	if o = observed(t, root); o.State != ObserverNoConsent || o.Reason != want {
		t.Fatalf("without consent: %+v", o)
	}
}

func TestCursorProfilesCollapseOnlyWhenTheyAgree(t *testing.T) {
	for name, otherFile := range map[string]bool{"same file": false, "another file": true} {
		t.Run(name, func(t *testing.T) {
			root, config := observertest.Cursor(t, true)
			second := recordedBinding(t, root)
			second.BindingID = "second-binding"
			if otherFile {
				second.GlobalConfig = filepath.Join(filepath.Dir(config), "other.json")
				write(t, second.GlobalConfig, []byte(`{"schemaVersion":2}`))
			}
			observertest.CursorProfile(t, second, true)
			o := observed(t, root)
			if !otherFile {
				if o.State != ObserverManaged || o.Config != config {
					t.Fatalf("observer = %+v", o)
				}
				return
			}
			want := "More than one Cursor profile is set up with different settings. Change them through Cursor setup."
			if o.State != ObserverDamaged || o.Reason != want || o.Config != "" {
				t.Fatalf("observer = %+v", o)
			}
		})
	}
}

func TestObserverRunLimits(t *testing.T) {
	o := Observer{Binary: "/engine"}
	for _, c := range []struct {
		args  []string
		limit time.Duration
	}{
		{[]string{"config", "inspect"}, 10 * time.Second},
		{[]string{"config", "edit", "--stdin"}, 20 * time.Second},
	} {
		run := func(ctx context.Context, bin string, stdin []byte, args ...string) (string, string, error) {
			deadline, ok := ctx.Deadline()
			if left := time.Until(deadline); !ok || left > c.limit || left < c.limit-time.Second {
				t.Errorf("%v: %v left, want %v", args, left, c.limit)
			}
			if bin != "/engine" || string(stdin) != "in" || strings.Join(args, " ") != strings.Join(c.args, " ") {
				t.Errorf("ran %q %q %v", bin, stdin, args)
			}
			return "out", "diag", nil
		}
		stdout, stderr, err := o.Run(t.Context(), run, []byte("in"), c.args...)
		if stdout != "out" || stderr != "diag" || err != nil {
			t.Fatalf("Run = %q, %q, %v", stdout, stderr, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	killed := func(context.Context, string, []byte, ...string) (string, string, error) {
		return "", "", exitError(-1)
	}
	if _, _, err := o.Run(ctx, killed, nil, "config", "edit"); !errors.Is(err, context.Canceled) {
		t.Fatalf("an unfinished run must say why: %v", err)
	}
}

func TestRunIOKeepsStreamsApart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh")
	}
	stdout, stderr, err := ExecRunnerIO(t.Context(), "/bin/sh", []byte("in"), "-c", "cat; echo err >&2; exit 3")
	var exit interface{ ExitCode() int }
	if stdout != "in" || stderr != "err\n" || !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("ExecRunnerIO = %q, %q, %v", stdout, stderr, err)
	}
}

// The session-quiet store creates sessions/ before any agent is set up.
func TestObserversIgnoreASessionsOnlyControlRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "control")
	if err := installruntime.EnsurePrivateDirectory(filepath.Join(root, "sessions")); err != nil {
		t.Fatal(err)
	}
	got, err := Observers(t.Context(), "linux", "amd64", root)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("sessions-only control root: %#v, %v", got, err)
	}
}

// recordedBinding returns the only portable binding in the ledger under root.
func recordedBinding(t *testing.T, root string) (b portable.Binding) {
	t.Helper()
	ledger, _, err := installruntime.ReadOwnership(root)
	if err != nil {
		t.Fatal(err)
	}
	for key, c := range ledger.Consumers {
		if strings.HasPrefix(key, "portable:") {
			if err := json.Unmarshal([]byte(c.Registration), &b); err != nil {
				t.Fatal(err)
			}
		}
	}
	return b
}

func TestObserversListsPiFromBinding(t *testing.T) {
	root, config := observertest.Pi(t, true)
	write(t, config, []byte(`{"schemaVersion":2}`))
	o := observed(t, root)
	binding := recordedBinding(t, root)
	if o.Agent != "pi" || o.State != ObserverManaged || o.Reason != "" || o.ControlRoot != root ||
		o.Config != config || o.RuntimeRoot != binding.RuntimeRoot || o.Binary != "" {
		t.Fatalf("observer = %+v", o)
	}
	second := binding
	second.BindingID, second.GlobalConfig = "second-binding", config+".other"
	observertest.PiProfile(t, second, true)
	want := "More than one Pi profile is set up with different settings. Change them through Pi setup."
	if o = observed(t, root); o.State != ObserverDamaged || o.Reason != want || o.Config != "" || o.RuntimeRoot != "" {
		t.Fatalf("two files: %+v", o)
	}

	root, _ = observertest.Pi(t, false)
	want = "Desktop notifications weren't allowed when Pi was set up. Run its setup again with desktop allowed."
	if o = observed(t, root); o.State != ObserverNoConsent || o.Reason != want {
		t.Fatalf("without consent: %+v", o)
	}
	write(t, filepath.Join(root, "transaction.json"), []byte(`{}`)) // an unfinished setup
	want = "Pi is registered but its installation doesn't check out. Run its setup again."
	if o = observed(t, root); o.State != ObserverDamaged || o.Reason != want {
		t.Fatalf("recovery: %+v", o)
	}
}

func TestPiSymlinkedConfigIsDamaged(t *testing.T) {
	for name, plant := range map[string]func(string) error{
		"symlink": func(config string) error {
			return errors.Join(os.WriteFile(config+".real", []byte(`{}`), 0o600), os.Symlink(config+".real", config))
		},
		"dangling symlink": func(config string) error { return os.Symlink(config+".gone", config) },
		"directory":        func(config string) error { return os.Mkdir(config, 0o700) },
	} {
		t.Run(name, func(t *testing.T) {
			root, config := observertest.Pi(t, true)
			if err := plant(config); err != nil {
				t.Fatal(err)
			}
			want := "Pi is registered but its installation doesn't check out. Run its setup again."
			if o := observed(t, root); o.Agent != "pi" || o.State != ObserverDamaged || o.Reason != want {
				t.Fatalf("observer = %+v", o)
			}
		})
	}
}

func TestPiMissingFileKeepsObserverManaged(t *testing.T) {
	root, config := observertest.Pi(t, true)
	if o := observed(t, root); o.Agent != "pi" || o.State != ObserverManaged || o.Config != config {
		t.Fatalf("observer = %+v", o)
	}
	if _, err := os.Lstat(config); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discovery touched the settings file: %v", err)
	}
}

func TestObserversListsQoderFromConsumer(t *testing.T) {
	root, runtimeRoot := observertest.Qoder(t, true, "/engine", "binding")
	o := observed(t, root)
	if o.Agent != "qoder" || o.State != ObserverManaged || o.Reason != "" || o.ControlRoot != root ||
		o.RuntimeRoot != runtimeRoot || o.Config != "" || o.Binary != "" {
		t.Fatalf("observer = %+v", o)
	}
	write(t, filepath.Join(root, "transaction.json"), []byte(`{}`))
	damaged := "Qoder is registered but its installation doesn't check out. Run its setup again."
	if o = observed(t, root); o.State != ObserverDamaged || o.Reason != damaged {
		t.Fatalf("recovery: %+v", o)
	}
	root, _ = observertest.Qoder(t, true, "/engine")
	if o = observed(t, root); o.State != ObserverDamaged || o.Reason != damaged {
		t.Fatalf("one command: %+v", o)
	}
	root, _ = observertest.Qoder(t, false, "/engine", "binding")
	want := "Desktop notifications weren't allowed when Qoder was set up. Run its setup again with desktop allowed."
	if o = observed(t, root); o.State != ObserverNoConsent || o.Reason != want {
		t.Fatalf("without consent: %+v", o)
	}
}

func TestObserversListsGeminiFromRecord(t *testing.T) {
	const on = `{"geminiNotifications":{"desktop":true,"webhook":false}}`
	root, runtimeRoot := observertest.Gemini(t, on, "/engine", "gemini-event")
	o := observed(t, root)
	// Gemini's engine reads the shared settings file, so Config stays empty.
	if o.Agent != "gemini" || o.State != ObserverManaged || o.Reason != "" || o.ControlRoot != root ||
		o.RuntimeRoot != runtimeRoot || o.Config != "" || o.Binary != "" {
		t.Fatalf("observer = %+v", o)
	}
	write(t, filepath.Join(root, "transaction.json"), []byte(`{}`))
	damaged := "Gemini CLI is registered but its installation doesn't check out. Run its setup again."
	if o = observed(t, root); o.State != ObserverDamaged || o.Reason != damaged {
		t.Fatalf("recovery: %+v", o)
	}
	root, _ = observertest.Gemini(t, on) // no command
	if o = observed(t, root); o.State != ObserverDamaged || o.Reason != damaged {
		t.Fatalf("no command: %+v", o)
	}
}

// The ledger is edited in place, so the snapshot still reads: what the observer refuses is the edit itself.
func TestObserversGeminiDamagedByTheLedger(t *testing.T) {
	const on = `{"geminiNotifications":{"desktop":true,"webhook":false}}`
	damaged := "Gemini CLI is registered but its installation doesn't check out. Run its setup again."
	for name, edit := range map[string]func(ledger map[string]any){
		"owned by another installer": func(l map[string]any) { l["Owner"] = "another-installer" },
		"empty runtime root": func(l map[string]any) {
			l["Consumers"].(map[string]any)["gemini-notifications"].(map[string]any)["RuntimeRoot"] = ""
		},
		"unchanged": func(map[string]any) {},
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := observertest.Gemini(t, on, "/engine", "gemini-event")
			path := filepath.Join(root, "ownership.json")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var ledger map[string]any
			if err := json.Unmarshal(raw, &ledger); err != nil {
				t.Fatal(err)
			}
			edit(ledger)
			if raw, err = json.Marshal(ledger); err != nil {
				t.Fatal(err)
			}
			write(t, path, raw)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			if _, err := installruntime.ReadPolicySnapshot(ctx, root); err != nil {
				t.Fatalf("the snapshot should still read, or the test proves nothing: %v", err)
			}
			o := observed(t, root)
			if name == "unchanged" {
				if o.State != ObserverManaged {
					t.Fatalf("control: %+v", o)
				}
				return
			}
			if o.State != ObserverDamaged || o.Reason != damaged {
				t.Fatalf("%+v", o)
			}
		})
	}
}

// internal/geminiinstall.channels decodes the route with struct tags: any
// capitalisation of the key and fields matches, both fields must be present,
// and desktop alone decides this app's switches.
func TestGeminiConsentReadAsTheEngineReadsIt(t *testing.T) {
	const noConsent = "Desktop notifications weren't allowed when Gemini CLI was set up. Run its setup again with desktop allowed."
	for name, tc := range map[string]struct {
		route string
		on    bool
	}{
		"route absent":        {"", false},
		"key absent":          {`{"foreign":{"keep":true}}`, false},
		"entry null":          {`{"geminiNotifications":null}`, false},
		"both fields true":    {`{"geminiNotifications":{"desktop":true,"webhook":true}}`, true},
		"webhook off":         {`{"geminiNotifications":{"desktop":true,"webhook":false}}`, true},
		"desktop off":         {`{"geminiNotifications":{"desktop":false,"webhook":true}}`, false},
		"key capitalised":     {`{"GeminiNotifications":{"desktop":true,"webhook":true}}`, true},
		"fields capitalised":  {`{"geminiNotifications":{"Desktop":true,"WEBHOOK":false}}`, true},
		"webhook missing":     {`{"geminiNotifications":{"desktop":true}}`, false},
		"desktop missing":     {`{"geminiNotifications":{"webhook":true}}`, false},
		"desktop not boolean": {`{"geminiNotifications":{"desktop":"true","webhook":true}}`, false},
		"entry not an object": {`{"geminiNotifications":true}`, false},
		"other agent's entry": {`{"qoderNotifications":{"desktop":true,"webhook":true}}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := observertest.Gemini(t, tc.route, "/engine", "gemini-event")
			o := observed(t, root)
			if tc.on && (o.State != ObserverManaged || o.Reason != "") ||
				!tc.on && (o.State != ObserverNoConsent || o.Reason != noConsent) {
				t.Fatalf("observer = %+v", o)
			}
		})
	}
}

// Detection comes from the install record only: a ~/.gemini folder lists nothing.
func TestGeminiNotDetectedFromHomeDir(t *testing.T) {
	home := t.TempDir()
	testenv.Set(t, home)
	if err := os.MkdirAll(filepath.Join(home, ".gemini", "extensions"), 0o700); err != nil {
		t.Fatal(err)
	}
	control := filepath.Join(t.TempDir(), "control")
	if err := installruntime.EnsurePrivateDirectory(control); err != nil {
		t.Fatal(err)
	}
	if got, err := Observers(t.Context(), "linux", "amd64", control); err != nil || len(got) != 0 {
		t.Fatalf("Observers = %+v, %v", got, err)
	}
}

// An agent's own folder never counts: only the ledger says what is set up.
func TestNoPiOrQoderWithoutLedger(t *testing.T) {
	home := t.TempDir()
	testenv.Set(t, home)
	if err := errors.Join(os.Mkdir(filepath.Join(home, ".pi"), 0o700), os.Mkdir(filepath.Join(home, ".qoder"), 0o700)); err != nil {
		t.Fatal(err)
	}
	control := filepath.Join(t.TempDir(), "control")
	if err := installruntime.EnsurePrivateDirectory(control); err != nil {
		t.Fatal(err)
	}
	if got, err := Observers(t.Context(), "linux", "amd64", control); err != nil || len(got) != 0 {
		t.Fatalf("Observers = %+v, %v", got, err)
	}
}
