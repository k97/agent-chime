package antigravityinstall

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/observerpolicy"
	"github.com/tailscale/hujson"
)

// Orca's real shape: a comment and trailing commas.
const orcaHooks = `{
  // Orca status hook
  "orca-status": {
    "Stop": [{"type": "command", "command": "orca hook stop", "timeout": 5},],
  },
}
`

const orcaPlain = `{
  "orca-status": {"Stop": [{"type": "command", "command": "orca hook stop"}]}
}
`

const wrapperPrefix = "{ (exec -- "
const wrapperSuffix = `) || :; } >/dev/null 2>&1; printf '{}\n'; exit 0`

func fixture(t *testing.T, control string) (context.Context, Request, string) {
	t.Helper()
	if _, ok := binaryName(runtime.GOOS, runtime.GOARCH); !ok {
		t.Skip("unsupported fixture host")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	base, err := installruntime.CanonicalPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "TEST-home")
	r := Request{Action: Install, ControlRoot: filepath.Join(base, control), RuntimeRoot: filepath.Join(base, "runtime"),
		HomeDir: home, BinarySource: filepath.Join(base, "candidate"), Webhook: true, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
	writeCandidate(t, r.BinarySource, "fixture-v1")
	return ctx, r, filepath.Join(home, ".gemini", "config", "hooks.json")
}

// A real test executable passes the header and writer checks; agents never run it.
func writeCandidate(t *testing.T, path, tag string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, []byte(tag)...), 0700); err != nil {
		t.Fatal(err)
	}
}

func writeHooks(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// member returns a top-level member's exact name and value bytes, nil when absent.
func member(t *testing.T, data []byte, key string) []byte {
	t.Helper()
	v, err := hujson.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range v.Value.(*hujson.Object).Members {
		if m.Name.Value.(hujson.Literal).String() == key {
			return append(m.Name.Pack(), m.Value.Pack()...)
		}
	}
	return nil
}

func ourCommand(t *testing.T, data []byte) (string, float64) {
	t.Helper()
	standard, err := hujson.Standardize(data)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]struct {
		Stop []struct {
			Type, Command string
			Timeout       float64
		}
	}
	if err := json.Unmarshal(standard, &doc); err != nil || len(doc[hookKey].Stop) != 1 || doc[hookKey].Stop[0].Type != "command" {
		t.Fatalf("our member: %s %v", standard, err)
	}
	return doc[hookKey].Stop[0].Command, doc[hookKey].Stop[0].Timeout
}

// shellWords strips the wrapper's fixed prefix and suffix and lets /bin/sh split the rest.
func shellWords(t *testing.T, command string) []string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh")
	}
	if !strings.HasPrefix(command, wrapperPrefix) || !strings.HasSuffix(command, wrapperSuffix) {
		t.Fatalf("command lacks the wrapper: %q", command)
	}
	words := strings.TrimSuffix(strings.TrimPrefix(command, wrapperPrefix), wrapperSuffix)
	out, err := exec.Command("/bin/sh", "-c", `printf '%s\n' `+words).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
}

func ledger(t *testing.T, root string) installruntime.Ledger {
	t.Helper()
	l, recovery, err := installruntime.ReadOwnership(root)
	if err != nil || recovery {
		t.Fatalf("ledger: %v %v", recovery, err)
	}
	return l
}

func assertArgvMatchesLedger(t *testing.T, root string, data []byte) {
	t.Helper()
	command, timeout := ourCommand(t, data)
	if timeout != 10 {
		t.Fatalf("timeout %v", timeout)
	}
	want := ledger(t, root).Consumers[consumerID].Commands
	if got := shellWords(t, command); len(want) != 6 || want[1] != "antigravity-event" || !reflect.DeepEqual(got, want) {
		t.Fatalf("argv %q, ledger %q", got, want)
	}
}

func TestInstallAddsOnlyOurKey(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	data := read(t, hooks)
	if !bytes.Equal(member(t, data, "orca-status"), member(t, []byte(orcaHooks), "orca-status")) {
		t.Fatalf("orca-status changed:\n%s", data)
	}
	command, _ := ourCommand(t, data)
	if !strings.HasSuffix(command, `printf '{}\n'; exit 0`) {
		t.Fatalf("command %q", command)
	}
	assertArgvMatchesLedger(t, r.ControlRoot, data)
	if _, err := os.Stat(filepath.Join(r.ControlRoot, receiptName)); err != nil {
		t.Fatal(err)
	}
	if err := installruntime.CheckPrivateControlRoot(filepath.Join(r.ControlRoot, "antigravity-observations")); err != nil {
		t.Fatal(err)
	}
}

func TestControlRootWithSpace(t *testing.T) {
	ctx, r, hooks := fixture(t, "control root")
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	assertArgvMatchesLedger(t, r.ControlRoot, read(t, hooks))
}

func TestHookCommandMissingBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh")
	}
	command, err := hookCommand([]string{filepath.Join(t.TempDir(), "missing binary"), "antigravity-event"})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-c", command)
	cmd.Stdin = strings.NewReader("{}")
	out, err := cmd.Output()
	if err != nil || string(out) != "{}\n" {
		t.Fatalf("output %q, err %v", out, err)
	}
}

func TestRemoveKeepsForeignBytes(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(read(t, hooks), []byte("orca hook stop"), []byte("orca hook stop --edited"), 1)
	writeHooks(t, hooks, string(edited))
	r.Action = Remove
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	data := read(t, hooks)
	if !bytes.Equal(member(t, data, "orca-status"), member(t, edited, "orca-status")) || member(t, data, hookKey) != nil {
		t.Fatalf("after remove:\n%s", data)
	}
}

// Install then remove leaves every byte as it was, Orca's trailing comma included.
func TestInstallRemoveRoundTripWholeFile(t *testing.T) {
	for name, original := range map[string]string{"trailing comma": orcaHooks, "no trailing comma": orcaPlain} {
		t.Run(name, func(t *testing.T) {
			ctx, r, hooks := fixture(t, "control")
			writeHooks(t, hooks, original)
			if err := Apply(ctx, r); err != nil {
				t.Fatal(err)
			}
			r.Action = Remove
			if err := Apply(ctx, r); err != nil {
				t.Fatal(err)
			}
			if data := read(t, hooks); !bytes.Equal(data, []byte(original)) {
				t.Fatalf("round trip:\n%s", data)
			}
		})
	}
}

func TestDigestSurvivesReformat(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	before := read(t, hooks)
	reformatted, err := hujson.Format(before)
	if err != nil || bytes.Equal(reformatted, before) {
		t.Fatalf("reformat did nothing: %v", err)
	}
	writeHooks(t, hooks, string(reformatted))
	var notes []string
	r.Action, r.Notice = Remove, func(s string) { notes = append(notes, s) }
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if data := read(t, hooks); member(t, data, hookKey) != nil || member(t, data, "orca-status") == nil || len(notes) != 0 {
		t.Fatalf("reformatted member not recognized: %q\n%s", notes, data)
	}
}

func TestForeignAgentChimeKeyRefused(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	foreign := `{"agent-chime": {"Stop": [{"type": "command", "command": "someone else"}]}}`
	writeHooks(t, hooks, foreign)
	err := Apply(ctx, r)
	if err == nil || !strings.Contains(err.Error(), hookKey) {
		t.Fatalf("want refusal naming %s, got %v", hookKey, err)
	}
	if string(read(t, hooks)) != foreign {
		t.Fatal("refused install changed hooks.json")
	}
}

func TestCreateThenRemoveDeletesOwnFile(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if member(t, read(t, hooks), hookKey) == nil {
		t.Fatal("created file lacks our member")
	}
	r.Action = Remove
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(hooks); !os.IsNotExist(err) {
		t.Fatalf("hooks.json left behind: %v", err)
	}
}

func TestRemoveTurnsRouteOff(t *testing.T) {
	ctx, r, _ := fixture(t, "control")
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.Action = Remove
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	assertRemoved(t, ctx, r.ControlRoot)
}

func assertRemoved(t *testing.T, ctx context.Context, root string) {
	t.Helper()
	s, err := installruntime.ReadPolicySnapshot(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	d, w, err := observerpolicy.RouteChannels(s.Fields["route"], routeKey)
	if err != nil || d || w {
		t.Fatalf("route %s: %v %v %v", s.Fields["route"], d, w, err)
	}
	if _, ok := s.Installation.Ledger.Consumers[consumerID]; ok {
		t.Fatal("consumer still registered")
	}
}

func TestRemoveWhenAbsentIsNoop(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	r.Action = Remove
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(r.ControlRoot); !os.IsNotExist(err) {
		t.Fatalf("remove wrote the control root: %v", err)
	}
	if string(read(t, hooks)) != orcaHooks {
		t.Fatal("remove changed hooks.json")
	}
}

// Update cannot move the runtime binary, so the command stays; only the binary bytes change.
func TestUpdateKeepsOurMember(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	before := read(t, hooks)
	writeCandidate(t, r.BinarySource, "fixture-v2")
	r.Action = Update
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	data := read(t, hooks)
	if !bytes.Equal(data, before) {
		t.Fatalf("update changed hooks.json:\n%s", data)
	}
	l := ledger(t, r.ControlRoot)
	rc, _, err := readReceipt(r.ControlRoot, l)
	if err != nil {
		t.Fatal(err)
	}
	if got, present, err := memberDigest(data); err != nil || !present || got != rc.Digest {
		t.Fatalf("member digest %s, receipt %s: %v", got, rc.Digest, err)
	}
	assertArgvMatchesLedger(t, r.ControlRoot, data)
	installed := read(t, l.Consumers[consumerID].Commands[0])
	if !bytes.Equal(installed, read(t, r.BinarySource)) {
		t.Fatal("installed binary does not hold the new bytes")
	}
}

func TestRemoveDriftedMemberKept(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(read(t, hooks), []byte(`"timeout": 10`), []byte(`"timeout": 11`), 1)
	writeHooks(t, hooks, string(edited))
	var notes []string
	r.Action, r.Notice = Remove, func(s string) { notes = append(notes, s) }
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(read(t, hooks), edited) {
		t.Fatal("drifted member was not kept")
	}
	if len(notes) != 1 || !strings.Contains(notes[0], hookKey) {
		t.Fatalf("notice %q", notes)
	}
	assertRemoved(t, ctx, r.ControlRoot)
}

// With another consumer on the runtime, remove deletes only our receipt and member.
func TestRemoveWithSharedRuntime(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	l := ledger(t, r.ControlRoot)
	binary := l.Consumers[consumerID].Commands[0]
	if _, err := installruntime.Commit(ctx, installruntime.Request{ControlRoot: r.ControlRoot, RuntimeRoot: r.RuntimeRoot,
		Owner: "existing-installer", ConsumerID: "test-sibling", Consumer: installruntime.Consumer{Registration: filepath.Join(r.RuntimeRoot, "sibling")},
		ExpectedGeneration: &l.Generation}); err != nil {
		t.Fatal(err)
	}
	r.Action = Remove
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(r.ControlRoot, receiptName)); !os.IsNotExist(err) {
		t.Fatalf("receipt survived: %v", err)
	}
	if _, ok := ledger(t, r.ControlRoot).Consumers["test-sibling"]; !ok {
		t.Fatal("removal removed a sibling")
	}
	if _, err := os.Stat(binary); err != nil {
		t.Fatal("removal removed the shared binary")
	}
	data := read(t, hooks)
	if member(t, data, hookKey) != nil || !bytes.Equal(member(t, data, "orca-status"), member(t, []byte(orcaHooks), "orca-status")) {
		t.Fatalf("after shared remove:\n%s", data)
	}
	assertRemoved(t, ctx, r.ControlRoot)
}

// olderEngine stands in for an install by an engine that rendered our member
// differently: it rewrites the member and commits a receipt with its digest.
func olderEngine(t *testing.T, ctx context.Context, r Request, hooks string) []byte {
	t.Helper()
	older := bytes.Replace(read(t, hooks), []byte(`"timeout": 10`), []byte(`"timeout": 11`), 1)
	writeHooks(t, hooks, string(older))
	sum, present, err := memberDigest(older)
	if err != nil || !present {
		t.Fatal(err)
	}
	l := ledger(t, r.ControlRoot)
	rc, _, err := readReceipt(r.ControlRoot, l)
	if err != nil {
		t.Fatal(err)
	}
	rc.Digest = sum
	data, err := receiptBytes(rc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.ControlRoot, receiptName)
	before, _ := installruntime.OwnedFile(l, path)
	if _, err := installruntime.Commit(ctx, installruntime.Request{ControlRoot: r.ControlRoot, RuntimeRoot: r.RuntimeRoot,
		Owner: "existing-installer", ConsumerID: consumerID, Consumer: l.Consumers[consumerID], ExpectedGeneration: &l.Generation,
		Files: []installruntime.File{{Path: path, Before: before, Data: data, Mode: 0600}}}); err != nil {
		t.Fatal(err)
	}
	return older
}

func TestUpdateReplacesOlderFormatMember(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	current := read(t, hooks)
	older := olderEngine(t, ctx, r, hooks)
	oldDigest, _, _ := memberDigest(older)
	r.Action = Update
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if data := read(t, hooks); !bytes.Equal(data, current) {
		t.Fatalf("update did not restore the current render:\n%s", data)
	}
	rc, _, err := readReceipt(r.ControlRoot, ledger(t, r.ControlRoot))
	if err != nil || rc.Digest == oldDigest {
		t.Fatalf("receipt digest did not move: %v", err)
	}
	assertArgvMatchesLedger(t, r.ControlRoot, read(t, hooks))
}

func TestRemoveDeletesOlderFormatMember(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaPlain)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	olderEngine(t, ctx, r, hooks)
	var notes []string
	r.Action, r.Notice = Remove, func(s string) { notes = append(notes, s) }
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if data := read(t, hooks); string(data) != orcaPlain || len(notes) != 0 {
		t.Fatalf("older member not removed: %q\n%s", notes, data)
	}
	assertRemoved(t, ctx, r.ControlRoot)
}

// A member matching neither the receipt nor the current render is never edited.
func TestUnknownMemberRefused(t *testing.T) {
	ctx, r, hooks := fixture(t, "control")
	writeHooks(t, hooks, orcaHooks)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	olderEngine(t, ctx, r, hooks)
	unknown := bytes.Replace(read(t, hooks), []byte(`"timeout": 11`), []byte(`"timeout": 12`), 1)
	writeHooks(t, hooks, string(unknown))
	r.Action = Update
	if err := Apply(ctx, r); err == nil || !strings.Contains(err.Error(), hookKey) {
		t.Fatalf("update accepted an unknown member: %v", err)
	}
	if !bytes.Equal(read(t, hooks), unknown) {
		t.Fatal("refused update changed hooks.json")
	}
	var notes []string
	r.Action, r.Notice = Remove, func(s string) { notes = append(notes, s) }
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(read(t, hooks), unknown) || len(notes) != 1 || !strings.Contains(notes[0], hookKey) {
		t.Fatalf("remove touched an unknown member: %q", notes)
	}
}

func TestRepairedHooksFileIsRemovedOnlyIfWeCreatedIt(t *testing.T) {
	for name, tc := range map[string]struct{ existed, deleted, wantGone bool }{
		"we created it, deleted, repaired": {false, true, true},
		"user's file, deleted, repaired":   {true, true, true}, // the repair recreated it; we own that file
		"user's file kept":                 {true, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, r, hooks := fixture(t, "control")
			if tc.existed {
				writeHooks(t, hooks, orcaHooks)
			}
			if err := Apply(ctx, r); err != nil {
				t.Fatal(err)
			}
			if tc.deleted {
				if err := os.Remove(hooks); err != nil {
					t.Fatal(err)
				}
			}
			writeCandidate(t, r.BinarySource, "fixture-v2")
			r.Action = Update
			if err := Apply(ctx, r); err != nil {
				t.Fatal(err)
			}
			r.Action = Remove
			if err := Apply(ctx, r); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(hooks); os.IsNotExist(err) != tc.wantGone {
				t.Fatalf("wantGone=%v: hooks.json after remove: %v", tc.wantGone, err)
			}
		})
	}
}
