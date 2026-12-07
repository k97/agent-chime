package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
)

// fakeEngine records calls and writes nothing unless apply is set.
type fakeEngine struct {
	inspectOut, inspectStderr string
	inspectErr                error
	editStderr                string
	editErr                   error
	apply                     func(stdin []byte) // stands in for a successful edit
	edits                     [][]string
	stdin                     []byte
}

func (f *fakeEngine) run(_ context.Context, stdin []byte, args ...string) (string, string, error) {
	if args[1] == "inspect" {
		want := []string{"config", "inspect", "--target", "opencode", "--control-root"}
		if len(args) != 7 || !slices.Equal(args[:5], want) || args[6] != "--json" {
			return "", "", errors.New("unexpected inspect arguments")
		}
		return f.inspectOut, f.inspectStderr, f.inspectErr
	}
	f.edits, f.stdin = append(f.edits, args), stdin
	if f.editErr == nil && f.apply != nil {
		f.apply(stdin)
	}
	return "", f.editStderr, f.editErr
}

const inspectRev1 = `{"valid":true,"revision":"rev-1"}`

func openCode(t *testing.T, file string) (OpenCodeSource, *fakeEngine) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), `chime\open`) // a backslash, as in setup, for wantPathOnce
	src := OpenCodeSource{ControlRoot: dir, Config: filepath.Join(dir, "agent-notifications.json"), RuntimeRoot: filepath.Join(dir, "runtime")}
	write(t, src.Config, file)
	return src, &fakeEngine{inspectOut: inspectRev1}
}

const plainOpenCode = `{"schemaVersion":1,"notifications":{"desktop":{"enabled":true,"sound":false}}}`

func loadOpenCode(t *testing.T, src OpenCodeSource, f *fakeEngine) CueView {
	t.Helper()
	v, err := LoadOpenCode(context.Background(), src, f.run)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func saveOpenCode(src OpenCodeSource, f *fakeEngine, revision string, changes ...CueChange) error {
	_, err := SaveOpenCode(context.Background(), src, f.run, revision, changes)
	return err
}

func TestOpenCodeSaveGoesThroughTheInstalledEngine(t *testing.T) {
	src, f := openCode(t, plainOpenCode)
	v := loadOpenCode(t, src, f)
	var statuses []string
	for _, e := range v.Events {
		statuses = append(statuses, e.Status)
	}
	if want := []string{"task_complete", "question", "permission_request", "opencode_error"}; !slices.Equal(statuses, want) || !slices.Equal(CueEvents("opencode"), want) {
		t.Fatalf("events = %v", statuses)
	}
	if v.Agent != "opencode" || v.Path != src.Config || v.SystemSound || !v.DesktopEnabled || v.ReadOnly != "" || v.Revision != "rev-1" {
		t.Fatalf("view = %+v", v)
	}
	before := readFile(t, src.Config)
	if err := saveOpenCode(src, f, "rev-1", CueChange{Field: "sound", On: true}); err != nil {
		t.Fatal(err)
	}
	want := []string{"config", "edit", "--target", "opencode", "--control-root", src.ControlRoot, "--stdin", "--expect-revision", "rev-1"}
	if len(f.edits) != 1 || !slices.Equal(f.edits[0], want) {
		t.Fatalf("edit calls = %v", f.edits)
	}
	wantStdin(t, f.stdin, `{"set":{"/notifications/desktop/sound":true,"/notifications/desktop/systemSound":true}}`)
	if !bytes.Equal(before, readFile(t, src.Config)) {
		t.Fatal("the app wrote the file itself")
	}
}

func wantStdin(t *testing.T, got []byte, want string) {
	t.Helper()
	if !reflect.DeepEqual(decode(t, got), decode(t, []byte(want))) {
		t.Fatalf("stdin = %s, want %s", got, want)
	}
}

func TestOpenCodeSwitchPointers(t *testing.T) {
	const file = `{"schemaVersion":1,"notifications":{"desktop":{"enabled":true,"sound":true,"systemSound":true}},
		"statuses":{"question":{"desktop":{"enabled":false}},"opencode_error":{"enabled":false}}}`
	src, f := openCode(t, file)
	v := loadOpenCode(t, src, f)
	want := []Cue{{Status: "task_complete", Enabled: true}, {Status: "question"}, {Status: "permission_request", Enabled: true}, {Status: "opencode_error"}}
	if !v.SystemSound || !reflect.DeepEqual(v.Events, want) {
		t.Fatalf("view = %+v", v)
	}
	for _, c := range []struct {
		change CueChange
		stdin  string
	}{
		{CueChange{Field: "enabled", On: false}, `{"set":{"/notifications/desktop/enabled":false}}`},
		{CueChange{Field: "enabled", On: true}, `{"set":{"/notifications/desktop/enabled":true}}`},
		{CueChange{Field: "sound", On: false}, `{"set":{"/notifications/desktop/systemSound":false}}`},
		{CueChange{Status: "question", Field: "enabled", On: true}, `{"set":{"/statuses/question/desktop/enabled":true}}`},
		{CueChange{Status: "opencode_error", Field: "enabled", On: true}, `{"set":{"/statuses/opencode_error/enabled":true}}`},
		{CueChange{Status: "task_complete", Field: "enabled", On: false}, `{"set":{"/statuses/task_complete/enabled":false}}`},
	} {
		if err := saveOpenCode(src, f, "rev-1", c.change); err != nil {
			t.Fatalf("%+v: %v", c.change, err)
		}
		wantStdin(t, f.stdin, c.stdin)
	}
}

// The fake applies the sent edits with the engine's own raw editor, which
// refuses unknown pointers, and the reloaded view must show them.
func TestOpenCodeEditsAreAcceptedAndReadBack(t *testing.T) {
	src, f := openCode(t, `{"schemaVersion":1,"route":{"openCodeNotifications":{"desktop":true,"webhook":false}}}`)
	f.apply = func(stdin []byte) {
		var edits config.Edits
		dec := json.NewDecoder(bytes.NewReader(stdin))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&edits); err != nil {
			t.Fatal(err)
		}
		d, err := config.ParseDocument(readFile(t, src.Config), src.Config, true)
		if err != nil {
			t.Fatal(err)
		}
		next, err := config.ApplyRawEdits(d, edits, config.ValidationAssets(src.RuntimeRoot))
		if err != nil {
			t.Fatalf("engine refuses %s: %v", stdin, err)
		}
		write(t, src.Config, string(next.Bytes()))
	}
	for _, on := range []bool{false, true} {
		changes := []CueChange{{Field: "enabled", On: on}, {Field: "sound", On: on}}
		for _, status := range CueEvents("opencode") {
			changes = append(changes, CueChange{Status: status, Field: "enabled", On: on})
		}
		v, err := SaveOpenCode(context.Background(), src, f.run, "rev-1", changes)
		if err != nil {
			t.Fatal(err)
		}
		if v.DesktopEnabled != on || v.SystemSound != on {
			t.Fatalf("on=%t view = %+v", on, v)
		}
		for _, e := range v.Events {
			if e.Enabled != on {
				t.Fatalf("on=%t event = %+v", on, e)
			}
		}
	}
}

func TestOpenCodeStaleRevisionNeverRunsEdit(t *testing.T) {
	src, f := openCode(t, plainOpenCode)
	err := saveOpenCode(src, f, "old", CueChange{Field: "sound", On: true})
	wantCode(t, err, config.ConfigConflict)
	wantPathOnce(t, err, src.Config)
	if len(f.edits) != 0 {
		t.Fatalf("edit ran: %v", f.edits)
	}
}

func TestOpenCodeEditErrors(t *testing.T) {
	exit := errors.New("exit status 1")
	for name, c := range map[string]struct {
		stderr  string
		err     error
		code    config.Code
		recover bool
	}{
		"engine conflict":   {"ConfigConflict\n", exit, config.ConfigConflict, false},
		"second line":       {"ConfigPermissionDenied\nACL rejection: reason=x\n", exit, config.ConfigPermissionDenied, false},
		"recovery required": {"ConfigRecoveryRequired\n", exit, config.ConfigRecoveryRequired, true},
		"uncertain":         {"ConfigCommitUncertain\n", exit, config.ConfigCommitUncertain, true},
		"timeout":           {"", context.DeadlineExceeded, config.ConfigCommitUncertain, true},
		"timeout with code": {"ConfigConflict\n", context.DeadlineExceeded, config.ConfigCommitUncertain, true},
		"canceled":          {"", context.Canceled, config.ConfigCommitUncertain, true},
		"unreadable stderr": {"panic: boom\n", exit, config.ConfigCommitUncertain, true},
		"silent failure":    {"", exit, config.ConfigCommitUncertain, true},
	} {
		t.Run(name, func(t *testing.T) {
			src, f := openCode(t, plainOpenCode)
			f.editStderr, f.editErr = c.stderr, c.err
			err := saveOpenCode(src, f, "rev-1", CueChange{Field: "sound", On: true})
			wantCode(t, err, c.code)
			wantPathOnce(t, err, src.Config)
			// The frontend picks its reload branch by the code in the message.
			if !strings.Contains(err.Error(), string(c.code)) {
				t.Fatalf("code missing from %q", err)
			}
			if got := strings.HasPrefix(err.Error(), "If OpenCode alerts stop, run setup-opencode recover. "); got != c.recover {
				t.Fatalf("recover advice = %t in %q", got, err)
			}
		})
	}
}

func TestOpenCodeKilledEditIsUncertain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a signal")
	}
	killed := exec.Command("sh", "-c", "kill -9 $$").Run()
	src, f := openCode(t, plainOpenCode)
	f.editStderr, f.editErr = "ConfigConflict\n", killed
	wantCode(t, saveOpenCode(src, f, "rev-1", CueChange{Field: "sound", On: true}), config.ConfigCommitUncertain)
}

// The engine committed, so a failed read afterwards must not read as a failed save.
func TestOpenCodeReloadFailureAfterEditIsUncertain(t *testing.T) {
	src, f := openCode(t, plainOpenCode)
	f.apply = func([]byte) { write(t, src.Config, "{") }
	err := saveOpenCode(src, f, "rev-1", CueChange{Field: "sound", On: true})
	wantCode(t, err, config.ConfigCommitUncertain)
	wantPathOnce(t, err, src.Config)
	if !strings.HasPrefix(err.Error(), "If OpenCode alerts stop, run setup-opencode recover. ") {
		t.Fatalf("no recover advice in %q", err)
	}
}

func TestOpenCodeOldEngineIsReadOnly(t *testing.T) {
	exit := errors.New("exit status 1")
	for name, c := range map[string]struct {
		out, stderr string
		err         error
		code        string
	}{
		"refused":     {"", "ConfigInvalid\n", exit, "ConfigInvalid"},
		"known code":  {"", "ConfigRecoveryRequired\n", exit, "ConfigRecoveryRequired"},
		"not json":    {"usage: claude-notifications", "", nil, "ConfigInvalid"},
		"invalid":     {`{"valid":false,"revision":"rev-1","errorCode":"ConfigUnsupportedSchema"}`, "", nil, "ConfigUnsupportedSchema"},
		"no revision": {`{"valid":true}`, "", nil, "ConfigInvalid"},
	} {
		t.Run(name, func(t *testing.T) {
			src, f := openCode(t, plainOpenCode)
			f.inspectOut, f.inspectStderr, f.inspectErr = c.out, c.stderr, c.err
			v := loadOpenCode(t, src, f)
			want := "The installed OpenCode engine can't open these settings for editing (" + c.code + "). Update it with setup-opencode."
			if v.ReadOnly != want || v.Revision != "" || len(v.Events) != 4 || !v.DesktopEnabled {
				t.Fatalf("view = %+v", v)
			}
			for _, revision := range []string{"", "rev-1"} {
				wantCode(t, saveOpenCode(src, f, revision, CueChange{Field: "sound", On: true}), config.Code(c.code))
			}
			if len(f.edits) != 0 {
				t.Fatalf("edit ran: %v", f.edits)
			}
		})
	}
}

func TestOpenCodeRefusesForeignChanges(t *testing.T) {
	src, f := openCode(t, plainOpenCode)
	for _, c := range []CueChange{
		{Field: "volume", On: true},
		{Field: "title", On: true},
		{Status: "api_error", Field: "enabled", On: true},
		{Status: "question", Field: "sound", On: true},
		{Field: "sound", Inherit: true},
		{Status: "question", Field: "enabled", Inherit: true},
	} {
		if err := saveOpenCode(src, f, "rev-1", c); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	if len(f.edits) != 0 {
		t.Fatalf("edit ran: %v", f.edits)
	}
}

func TestOpenCodeReadsOnlyASmallRegularFile(t *testing.T) {
	src, f := openCode(t, plainOpenCode+strings.Repeat(" ", 64<<10))
	_, err := LoadOpenCode(context.Background(), src, f.run)
	wantCode(t, err, config.ConfigInvalid)

	target := src.Config + ".target"
	write(t, target, plainOpenCode)
	if err := os.Remove(src.Config); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, src.Config); err != nil {
		t.Skip(err)
	}
	_, err = LoadOpenCode(context.Background(), src, f.run)
	wantCode(t, err, config.ConfigInvalid)
}

func TestForgetOpenCodeRemovesOnlyTheCueSwitches(t *testing.T) {
	const file = `{"schemaVersion":1,"notifications":{"desktop":{"enabled":true,"sound":true,"volume":1},"webhook":{"enabled":true}},
		"statuses":{"question":{"desktop":{"enabled":false}},"opencode_error":{"title":"x"}}}`
	src, f := openCode(t, file)
	if err := ForgetOpenCode(context.Background(), src, f.run); err != nil {
		t.Fatal(err)
	}
	wantStdin(t, f.stdin, `{"remove":["/notifications/desktop/enabled","/notifications/desktop/sound","/statuses/question/desktop/enabled"]}`)
	// Nothing to remove, and an absent file: the engine is not asked to edit.
	src, f = openCode(t, `{"schemaVersion":1,"notifications":{"desktop":{"volume":1}}}`)
	absent := OpenCodeSource{ControlRoot: src.ControlRoot, Config: src.Config + ".none"}
	if err := errors.Join(ForgetOpenCode(context.Background(), src, f.run), ForgetOpenCode(context.Background(), absent, func(context.Context, []byte, ...string) (string, string, error) {
		t.Fatal("the engine ran for an absent file")
		return "", "", nil
	})); err != nil || len(f.edits) != 0 {
		t.Fatalf("err %v, edits %v", err, f.edits)
	}
}
