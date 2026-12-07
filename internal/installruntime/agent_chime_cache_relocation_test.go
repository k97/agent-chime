package installruntime

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAgentChimeCacheRelocationKeepsSharedRoot(t *testing.T) {
	t.Run("shared-root", func(t *testing.T) {
		f := newCacheReleaseFixture(t)
		plugin := filepath.Join(f.root, "opencode", "plugins", "agent-notifications.js")
		f.mustInstall(t, "opencode-notifications", f.shared, f.sharedPrimary, plugin)
		before := f.sharedSetup(t)
		newRoot := filepath.Join(filepath.Dir(f.claudeRoot), "2.0.1")
		newPrimary := filepath.Join(newRoot, "bin", "claude-notifications-linux-amd64")
		after, err := Commit(f.ctx, Request{ControlRoot: f.control, RuntimeRoot: newRoot, Owner: "existing-installer", ConsumerID: "claude-hooks",
			RelocateVersionedCache: true, Files: []File{{Path: newPrimary, Data: []byte("new" + WriterProtocolMarker), Mode: 0700}}})
		if err != nil {
			t.Fatalf("agent-chime cache relocation: %v", err)
		}
		if after.RuntimeRoot != f.shared || after.Consumers["claude-hooks"].RuntimeRoot != newRoot {
			t.Fatal("wrong record or Claude runtime root")
		}
		for _, id := range []string{"opencode-notifications", "gemini-notifications"} {
			if !reflect.DeepEqual(before.Consumers[id], after.Consumers[id]) {
				t.Fatalf("consumer changed: %s", id)
			}
		}
		for _, path := range []string{f.sharedPrimary, plugin} {
			if after.Files[path] != before.Files[path] {
				t.Fatalf("shared entry changed: %s", path)
			}
			if got, err := Fingerprint(path); err != nil || got != before.Files[path] {
				t.Fatalf("shared file changed: %s: %v", path, err)
			}
		}
		if owned := ownedUnder(after, f.claudeRoot); len(owned) != 0 || !after.Files[newPrimary].Exists {
			t.Fatalf("old cache still owned or new cache not owned: %v", owned)
		}
	})
	// An OpenCode sender recorded in Claude's agent-chime cache is carried over.
	t.Run("opencode-carried-over", func(t *testing.T) {
		f := newCacheReleaseFixture(t)
		f.mustInstall(t, "gemini-notifications", f.shared, f.sharedPrimary)
		f.mustInstall(t, "claude-hooks", f.claudeRoot, f.claudePrimary)
		plugin := filepath.Join(f.root, "opencode", "plugins", "agent-notifications.js")
		openCodePrimary := filepath.Join(f.claudeRoot, "claude-notifications-linux-amd64")
		if _, err := Commit(f.ctx, Request{ControlRoot: f.control, RuntimeRoot: f.claudeRoot, Owner: "existing-installer", ConsumerID: "opencode-notifications",
			Consumer: Consumer{Registration: plugin, Commands: []string{openCodePrimary, "opencode-event", "--protocol", "1"}},
			Files:    []File{{Path: openCodePrimary, Data: []byte("old" + WriterProtocolMarker), Mode: 0700}, {Path: plugin, Data: []byte("plugin"), Mode: 0600}}}); err != nil {
			t.Fatal(err)
		}
		newRoot := filepath.Join(filepath.Dir(f.claudeRoot), "2.0.1")
		newBytes := []byte("new" + WriterProtocolMarker)
		after, err := Commit(f.ctx, Request{ControlRoot: f.control, RuntimeRoot: newRoot, Owner: "existing-installer", ConsumerID: "claude-hooks",
			RelocateVersionedCache: true, Files: []File{{Path: filepath.Join(newRoot, "bin", "claude-notifications-linux-amd64"), Data: newBytes, Mode: 0700}}})
		if err != nil {
			t.Fatalf("agent-chime cache relocation with OpenCode: %v", err)
		}
		data, err := os.ReadFile(openCodePrimary)
		if err != nil || !bytes.Equal(data, newBytes) || !after.Files[openCodePrimary].Exists || after.Consumers["opencode-notifications"].RuntimeRoot != f.claudeRoot {
			t.Fatalf("OpenCode sender not carried over: %v", err)
		}
	})
}

func TestAgentChimeToOriginalCacheMoveRefused(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "home", ".claude", "plugins", "cache")
	chime := filepath.Join(root, "agent-chime", "claude-notifications-go")
	original := filepath.Join(root, "claude-notifications-go", "claude-notifications-go")
	other := filepath.Join(root, "other-marketplace", "claude-notifications-go")
	for _, c := range []struct {
		from, to string
		want     bool
	}{
		{filepath.Join(chime, "2.0.0"), filepath.Join(chime, "2.0.1"), true},
		{filepath.Join(original, "1.49.1"), filepath.Join(original, "1.50.0"), true},
		{filepath.Join(other, "2.0.0"), filepath.Join(other, "2.0.1"), false},
		{filepath.Join(chime, "2.0.0"), filepath.Join(original, "2.0.1"), false},
		{filepath.Join(original, "2.0.0"), filepath.Join(chime, "2.0.1"), false},
	} {
		if got := versionedClaudeCachePeers(c.from, c.to); got != c.want {
			t.Errorf("versionedClaudeCachePeers(%s, %s) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
	for _, move := range [][2]string{{"agent-chime", "claude-notifications-go"}, {"claude-notifications-go", "agent-chime"}} {
		t.Run(move[0]+"-to-"+move[1], func(t *testing.T) {
			f := newCacheReleaseFixture(t)
			cache := filepath.Join(f.root, ".claude", "plugins", "cache")
			fromRoot := filepath.Join(cache, move[0], "claude-notifications-go", "2.0.0")
			toRoot := filepath.Join(cache, move[1], "claude-notifications-go", "2.0.1")
			f.mustInstall(t, "gemini-notifications", f.shared, f.sharedPrimary)
			before := f.mustInstall(t, "claude-hooks", fromRoot, filepath.Join(fromRoot, "bin", "claude-notifications-linux-amd64"))
			toPrimary := filepath.Join(toRoot, "bin", "claude-notifications-linux-amd64")
			_, err := Commit(f.ctx, Request{ControlRoot: f.control, RuntimeRoot: toRoot, Owner: "existing-installer", ConsumerID: "claude-hooks",
				RelocateVersionedCache: true, Files: []File{{Path: toPrimary, Data: []byte("new" + WriterProtocolMarker), Mode: 0700}}})
			if err == nil || !strings.Contains(err.Error(), "explicit takeover") {
				t.Fatalf("cross-marketplace move not refused: %v", err)
			}
			unchanged, pending, err := ReadOwnership(f.control)
			if err != nil || pending || !reflect.DeepEqual(before, unchanged) {
				t.Fatalf("refusal changed ownership: %v", err)
			}
			if _, err := os.Stat(toPrimary); !os.IsNotExist(err) {
				t.Fatal("refusal published the new sender")
			}
		})
	}
}
