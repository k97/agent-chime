package installruntime

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// cacheReleaseFixture models the prepared layout: the record's root is
// <control>/runtime and Claude's engine copy lives in its versioned plugin cache.
type cacheReleaseFixture struct {
	ctx                       context.Context
	root, control, shared     string
	claudeRoot, claudePrimary string
	sharedPrimary             string
}

func newCacheReleaseFixture(t *testing.T) cacheReleaseFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	control := filepath.Join(root, "control")
	claudeRoot := filepath.Join(root, ".claude", "plugins", "cache", "agent-chime", "claude-notifications-go", "2.0.0")
	return cacheReleaseFixture{ctx: ctx, root: root, control: control, shared: filepath.Join(control, "runtime"),
		claudeRoot: claudeRoot, claudePrimary: filepath.Join(claudeRoot, "bin", "claude-notifications-linux-amd64"),
		sharedPrimary: filepath.Join(control, "runtime", "bin", "claude-notifications-linux-amd64")}
}

// install registers id at runtimeRoot, (re)publishing paths with the observed
// preimage as the installer does.
func (f cacheReleaseFixture) install(t *testing.T, id, runtimeRoot string, paths ...string) (Ledger, error) {
	t.Helper()
	var files []File
	for _, path := range paths {
		before, err := Fingerprint(path)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, File{Path: path, Before: before, Data: []byte(id + WriterProtocolMarker), Mode: 0700})
	}
	return Commit(f.ctx, Request{ControlRoot: f.control, RuntimeRoot: runtimeRoot, Owner: "existing-installer", ConsumerID: id,
		Consumer: Consumer{Registration: id + " binding"}, Files: files})
}

func (f cacheReleaseFixture) mustInstall(t *testing.T, id, runtimeRoot string, paths ...string) Ledger {
	t.Helper()
	l, err := f.install(t, id, runtimeRoot, paths...)
	if err != nil {
		t.Fatalf("install %s: %v", id, err)
	}
	return l
}

func (f cacheReleaseFixture) remove(id, runtimeRoot string) (Ledger, error) {
	return Commit(f.ctx, Request{ControlRoot: f.control, RuntimeRoot: runtimeRoot, Owner: "existing-installer", ConsumerID: id, RemoveConsumer: true})
}

func ownedUnder(l Ledger, root string) []string {
	var owned []string
	for path := range l.Files {
		if pathWithinRoot(root, path) {
			owned = append(owned, path)
		}
	}
	return owned
}

// sharedSetup: Gemini at the record's root, then Claude alone in its cache.
func (f cacheReleaseFixture) sharedSetup(t *testing.T) Ledger {
	t.Helper()
	f.mustInstall(t, "gemini-notifications", f.shared, f.sharedPrimary)
	l := f.mustInstall(t, "claude-hooks", f.claudeRoot, f.claudePrimary)
	if l.RuntimeRoot != f.shared {
		t.Fatalf("record root = %s, want %s", l.RuntimeRoot, f.shared)
	}
	return l
}

func TestRemoveClaudeHooksDeownsVersionedCache(t *testing.T) {
	f := newCacheReleaseFixture(t)
	before := f.sharedSetup(t)
	after, err := f.remove("claude-hooks", f.claudeRoot)
	if err != nil {
		t.Fatalf("remove claude-hooks: %v", err)
	}
	if owned := ownedUnder(after, f.claudeRoot); len(owned) != 0 {
		t.Errorf("removed Claude cache still owned: %v", owned)
	}
	if _, err := os.Stat(f.claudePrimary); err != nil {
		t.Errorf("released cache file was deleted: %v", err)
	}
	if after.RuntimeRoot != f.shared || !reflect.DeepEqual(before.Consumers["gemini-notifications"], after.Consumers["gemini-notifications"]) ||
		after.Files[f.sharedPrimary] != before.Files[f.sharedPrimary] {
		t.Error("removal changed the shared record")
	}
	// Claude's 14-day cache cleanup deletes the folder.
	if err := os.RemoveAll(f.claudeRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := f.install(t, "gemini-notifications", f.shared, f.sharedPrimary); err != nil {
		t.Fatalf("Gemini commit after Claude's cache cleanup: %v", err)
	}
}

func TestRemoveClaudeHooksAfterCachePruned(t *testing.T) {
	f := newCacheReleaseFixture(t)
	f.sharedSetup(t)
	if err := os.RemoveAll(f.claudeRoot); err != nil {
		t.Fatal(err)
	}
	after, err := f.remove("claude-hooks", f.claudeRoot)
	if err != nil {
		t.Fatalf("remove claude-hooks after cache pruned: %v", err)
	}
	if owned := ownedUnder(after, f.claudeRoot); len(owned) != 0 {
		t.Errorf("pruned Claude cache still owned: %v", owned)
	}
	if _, err := os.Stat(f.claudeRoot); !os.IsNotExist(err) {
		t.Errorf("removal recreated the pruned cache: %v", err)
	}
	if _, err := f.install(t, "gemini-notifications", f.shared, f.sharedPrimary); err != nil {
		t.Fatalf("Gemini commit after removal: %v", err)
	}
}

// Claude set up first (the old way): its cache is the record's root, so its
// files stay owned when it leaves.
func TestRemoveRootConsumerKeepsFilesOwned(t *testing.T) {
	f := newCacheReleaseFixture(t)
	f.mustInstall(t, "claude-hooks", f.claudeRoot, f.claudePrimary)
	before := f.mustInstall(t, "gemini-notifications", f.shared, f.sharedPrimary)
	after, err := f.remove("claude-hooks", f.claudeRoot)
	if err != nil {
		t.Fatal(err)
	}
	if after.RuntimeRoot != f.claudeRoot || !reflect.DeepEqual(before.Files, after.Files) {
		t.Fatal("record-root removal released files")
	}
}

// Another consumer still runs from Claude's cache, so its files stay owned.
func TestRemoveSharedRootConsumerKeepsFilesOwned(t *testing.T) {
	f := newCacheReleaseFixture(t)
	f.sharedSetup(t)
	before := f.mustInstall(t, "portable:claude", f.claudeRoot)
	after, err := f.remove("claude-hooks", f.claudeRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Files, after.Files) || len(ownedUnder(after, f.claudeRoot)) == 0 {
		t.Fatal("shared-root removal released files")
	}
}

// Only claude-hooks releases a cache folder; any other consumer behaves as before.
func TestRemoveCodexWhileOthersStayUnchanged(t *testing.T) {
	f := newCacheReleaseFixture(t)
	f.sharedSetup(t)
	codexRoot := filepath.Join(f.root, ".codex", "plugins", "cache", "agent-chime", "claude-notifications-go", "2.0.0")
	before := f.mustInstall(t, "portable:codex", codexRoot, filepath.Join(codexRoot, "bin", "claude-notifications-linux-amd64"))
	after, err := f.remove("portable:codex", codexRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Files, after.Files) || after.RuntimeRoot != before.RuntimeRoot {
		t.Fatal("Codex removal changed owned files")
	}
	for _, id := range []string{"claude-hooks", "gemini-notifications"} {
		if !reflect.DeepEqual(before.Consumers[id], after.Consumers[id]) {
			t.Fatalf("consumer changed: %s", id)
		}
	}
	if _, ok := after.Consumers["portable:codex"]; ok {
		t.Fatal("Codex consumer not removed")
	}
}

func TestReinstallClaudeIntoDeownedFolder(t *testing.T) {
	f := newCacheReleaseFixture(t)
	f.sharedSetup(t)
	released, err := f.remove("claude-hooks", f.claudeRoot)
	if err != nil {
		t.Fatal(err)
	}
	if owned := ownedUnder(released, f.claudeRoot); len(owned) != 0 {
		t.Fatalf("removed Claude cache still owned: %v", owned)
	}
	// Claude Code reuses the same versioned folder; its files are still there.
	after, err := f.install(t, "claude-hooks", f.claudeRoot, f.claudePrimary)
	if err != nil {
		t.Fatalf("reinstall into released folder: %v", err)
	}
	if !after.Files[f.claudePrimary].Exists || after.Consumers["claude-hooks"].RuntimeRoot != f.claudeRoot || after.RuntimeRoot != f.shared {
		t.Fatal("reinstall did not take ownership again")
	}
	if _, err := f.install(t, "gemini-notifications", f.shared, f.sharedPrimary); err != nil {
		t.Fatalf("Gemini commit after reinstall: %v", err)
	}
}

// claudeOnlySetup: the app's Claude Code setup after the preparation entry is
// retired, so claude-hooks is the record's only consumer, rooted at <control>/runtime.
func (f cacheReleaseFixture) claudeOnlySetup(t *testing.T) {
	t.Helper()
	const preparation = "agent-chime-runtime-preparation"
	f.mustInstall(t, preparation, f.shared, f.sharedPrimary)
	f.mustInstall(t, "claude-hooks", f.claudeRoot, f.claudePrimary)
	l, err := f.remove(preparation, f.shared)
	if err != nil {
		t.Fatal(err)
	}
	if l.RuntimeRoot != f.shared || len(l.Consumers) != 1 || l.Consumers["claude-hooks"].RuntimeRoot != f.claudeRoot {
		t.Fatalf("record = %s %v", l.RuntimeRoot, l.Consumers)
	}
}

// removeLastClaudeHooks removes the last consumer and checks the record is clean
// and the record root's files are deleted as for any final removal.
func (f cacheReleaseFixture) removeLastClaudeHooks(t *testing.T) {
	t.Helper()
	after, err := f.remove("claude-hooks", f.claudeRoot)
	if err != nil {
		t.Fatalf("remove last claude-hooks: %v", err)
	}
	if len(after.Consumers) != 0 || len(after.Files) != 0 {
		t.Errorf("record not clean: consumers %v, files %v", after.Consumers, after.Files)
	}
	if _, err := os.Stat(f.sharedPrimary); !os.IsNotExist(err) {
		t.Errorf("record root's file kept: %v", err)
	}
}

func TestRemoveLastClaudeHooksAfterCachePruned(t *testing.T) {
	f := newCacheReleaseFixture(t)
	f.claudeOnlySetup(t)
	if err := os.RemoveAll(f.claudeRoot); err != nil {
		t.Fatal(err)
	}
	f.removeLastClaudeHooks(t)
	if _, err := os.Stat(f.claudeRoot); !os.IsNotExist(err) {
		t.Errorf("removal recreated the pruned cache: %v", err)
	}
}

// Claude owns its cache folder: the last removal de-owns it and never deletes it.
func TestRemoveLastClaudeHooksKeepsCacheFiles(t *testing.T) {
	f := newCacheReleaseFixture(t)
	f.claudeOnlySetup(t)
	f.removeLastClaudeHooks(t)
	if data, err := os.ReadFile(f.claudePrimary); err != nil || string(data) != "claude-hooks"+WriterProtocolMarker {
		t.Errorf("Claude's cache file changed: %q, %v", data, err)
	}
}

// Claude set up from Terminal first: its cache is the record's root. Removing
// it as the last consumer forgets that root, so the next agent names a fresh one.
func TestLastRemovalClearsRecordRoot(t *testing.T) {
	f := newCacheReleaseFixture(t)
	if l := f.mustInstall(t, "claude-hooks", f.claudeRoot, f.claudePrimary); l.RuntimeRoot != f.claudeRoot {
		t.Fatalf("record root = %s, want %s", l.RuntimeRoot, f.claudeRoot)
	}
	after, err := f.remove("claude-hooks", f.claudeRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Consumers) != 0 || after.RuntimeRoot != "" {
		t.Fatalf("after last removal: root %q, consumers %v", after.RuntimeRoot, after.Consumers)
	}
	gemini, err := f.install(t, "gemini-notifications", f.shared, f.sharedPrimary)
	if err != nil {
		t.Fatalf("Gemini install after last removal: %v", err)
	}
	if gemini.RuntimeRoot != f.shared {
		t.Fatalf("record root = %s, want %s", gemini.RuntimeRoot, f.shared)
	}
}

// Another consumer stays: the record keeps its root.
func TestNonLastRemovalKeepsRecordRoot(t *testing.T) {
	f := newCacheReleaseFixture(t)
	f.mustInstall(t, "claude-hooks", f.claudeRoot, f.claudePrimary)
	f.mustInstall(t, "gemini-notifications", f.shared, f.sharedPrimary)
	after, err := f.remove("claude-hooks", f.claudeRoot)
	if err != nil {
		t.Fatal(err)
	}
	if after.RuntimeRoot != f.claudeRoot || len(after.Consumers) != 1 {
		t.Fatalf("after removal: root %q, consumers %v", after.RuntimeRoot, after.Consumers)
	}
}

// A pending intent still names the record's root after the last removal; the
// root is forgotten only once the intent is cleaned up.
func TestPendingIntentKeepsRecordRootUntilCleanup(t *testing.T) {
	f := newCacheReleaseFixture(t)
	installed := f.mustInstall(t, "claude-hooks", f.claudeRoot, f.claudePrimary)
	intent := filepath.Join(f.control, "portable-handoff.json")
	res := &PendingMutation{ID: "cache-root-intent", Owner: "existing-installer", IntentRef: intent}
	r := Request{ControlRoot: f.control, RuntimeRoot: f.claudeRoot, Owner: "existing-installer", ConsumerID: "claude-hooks",
		RefreshOnly: true, Reservation: res, ExpectedGeneration: &installed.Generation,
		Files: []File{{Path: intent, Data: []byte(`{"version":1}` + "\n"), Mode: 0600}}}
	held, err := Commit(f.ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Files, r.RefreshOnly, r.RemoveConsumer, r.ExpectedGeneration = nil, false, true, &held.Generation
	removed, err := Commit(f.ctx, r)
	if err != nil || len(removed.Consumers) != 0 || removed.PendingMutation == nil || removed.RuntimeRoot != f.claudeRoot {
		t.Fatalf("last removal with a pending intent: root %q, %+v, %v", removed.RuntimeRoot, removed.PendingMutation, err)
	}
	before, err := Fingerprint(intent)
	if err != nil {
		t.Fatal(err)
	}
	r.ConsumerID, r.RemoveConsumer, r.RefreshOnly, r.ClearReservation, r.ExpectedGeneration = "reservation-finalizer", false, true, true, &removed.Generation
	r.Files = []File{{Path: intent, Before: before, Remove: true}}
	cleared, err := Commit(f.ctx, r)
	if err != nil || cleared.PendingMutation != nil || cleared.RuntimeRoot != "" {
		t.Fatalf("after cleanup: root %q, %+v, %v", cleared.RuntimeRoot, cleared.PendingMutation, err)
	}
}
