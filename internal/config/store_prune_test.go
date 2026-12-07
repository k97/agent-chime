package config

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/internal/logging"
)

// pruneFixture initializes a settings file and returns an editor that commits
// a distinct volume each call with the given KeepBackups.
func pruneFixture(t *testing.T) (string, func(keep int) Result) {
	t.Helper()
	env := storeEnv(t)
	r, err := EnsureInitialized(context.Background(), InitRequest{Env: env})
	if err != nil {
		t.Fatal(err)
	}
	revision, n := r.Revision, 0
	return r.Selection.Path, func(keep int) Result {
		t.Helper()
		n++
		volume := json.RawMessage("0." + strings.Repeat("1", n))
		res, err := ApplyEdits(context.Background(), EditRequest{Env: env, ExpectRevision: revision, KeepBackups: keep,
			Edits: Edits{Set: map[string]json.RawMessage{"/notifications/desktop/volume": volume}}})
		if err != nil || !res.Changed || res.BackupPath == "" {
			t.Fatalf("edit %d: %+v %v", n, res, err)
		}
		revision = res.Revision
		return res
	}
}

func backupNames(t *testing.T, path string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(filepath.Base(path)) + `\.backup-[0-9a-f]{32}$`)
	var names []string
	for _, e := range entries {
		if pattern.MatchString(e.Name()) && e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	return names
}

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

func TestKeepBackupsPrunesOldestOnly(t *testing.T) {
	path, edit := pruneFixture(t)
	dir, base := filepath.Dir(path), filepath.Base(path)
	var old []Result
	for i := 0; i < 4; i++ {
		old = append(old, edit(0))
	}
	// Windows' ReplaceFileW leaves a second backup per commit, so count >= 4.
	if n := len(backupNames(t, path)); n < 4 {
		t.Fatalf("KeepBackups 0 kept %d of 4 backups", n)
	}
	for _, r := range old {
		if !exists(t, r.BackupPath) {
			t.Fatalf("KeepBackups 0 removed %s", r.BackupPath)
		}
	}
	// Order by modification time, not write order: the existing backups are
	// newer than the one the next commit writes, which must survive anyway.
	for i, r := range old {
		future := time.Now().Add(time.Duration(i+1) * time.Hour)
		if err := os.Chtimes(r.BackupPath, future, future); err != nil {
			t.Fatal(err)
		}
	}

	hex := strings.Repeat("a", 32)
	untouched := []string{
		"other.json.backup-" + hex,
		base + ".backup-" + strings.ToUpper(hex),
		base + ".backup-" + hex[:31],
		base + ".backup-" + hex + "a",
		base + ".backup-" + hex + ".json",
		base + ".tmp-" + hex,
		base + ".lock",
		"x" + base + ".backup-" + hex,
	}
	for _, name := range untouched {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
	}
	asDir := filepath.Join(dir, base+".backup-"+strings.Repeat("b", 32))
	if err := os.Mkdir(asDir, 0o700); err != nil {
		t.Fatal(err)
	}
	untouched = append(untouched, filepath.Base(asDir))
	target := filepath.Join(t.TempDir(), "target.json")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, base+".backup-"+strings.Repeat("c", 32))
	if err := os.Symlink(target, link); err != nil {
		t.Logf("symlink case skipped: %v", err)
	} else {
		untouched = append(untouched, filepath.Base(link))
	}

	latest := edit(2)
	got := backupNames(t, path)
	want := []string{filepath.Base(latest.BackupPath), filepath.Base(old[3].BackupPath)}
	if len(got) != 2 || !exists(t, latest.BackupPath) || !exists(t, old[3].BackupPath) {
		t.Fatalf("kept %v, want %v", got, want)
	}
	for _, name := range untouched {
		if !exists(t, filepath.Join(dir, name)) {
			t.Errorf("pruning removed %s", name)
		}
	}
	if !exists(t, target) {
		t.Error("pruning followed a symlink")
	}

	latest = edit(1)
	if got := backupNames(t, path); len(got) != 1 || got[0] != filepath.Base(latest.BackupPath) {
		t.Fatalf("KeepBackups 1 kept %v, want only %s", got, filepath.Base(latest.BackupPath))
	}
}

func TestPruneFailureKeepsSaveAndIsLogged(t *testing.T) {
	path, edit := pruneFixture(t)
	first := edit(0)
	edit(0)
	// A second link makes the backup unsafe to delete: pruning must leave it.
	if err := os.Link(first.BackupPath, filepath.Join(filepath.Dir(path), "pinned")); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	logDir := t.TempDir()
	if _, err := logging.InitLogger(logDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logging.Close() }) // Windows cannot remove an open file
	latest := edit(1)                         // fails the test unless the save itself succeeds
	if !exists(t, first.BackupPath) || !exists(t, latest.BackupPath) {
		t.Fatal("linked or newest backup removed")
	}
	if n := len(backupNames(t, path)); n != 2 {
		t.Fatalf("%d backups left, want the linked one and the newest", n)
	}
	log, err := os.ReadFile(logging.File().Name())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), filepath.Base(first.BackupPath)) {
		t.Fatalf("pruning failure not logged:\n%s", log)
	}
}
