package sessionquiet

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "agent-notifications")
	return New(root), root
}

func TestKey(t *testing.T) {
	key, err := Key("claude", "a")
	require.NoError(t, err)
	sum := sha256.Sum256([]byte("claude\x00a"))
	require.Equal(t, hex.EncodeToString(sum[:]), key)
	for _, p := range []string{"claude", "codex", "qoder", "gemini", "cursor", "pi", "opencode", "antigravity"} {
		_, err := Key(p, strings.Repeat("x", 1024))
		require.NoError(t, err, p)
	}
	for _, bad := range [][2]string{{"", "a"}, {"copilot", "a"}, {"claude", ""}, {"claude", "unknown"},
		{"claude", strings.Repeat("x", 1025)}, {"claude", "a\xff"}} {
		_, err := Key(bad[0], bad[1])
		require.ErrorIs(t, err, ErrNoSession, "%q", bad)
	}
}

func TestNoSharedKey(t *testing.T) {
	s, _ := newStore(t)
	require.NoError(t, s.SetDefaultLevel(MuteAll))
	for _, id := range []string{"", "unknown", strings.Repeat("x", 1025)} {
		require.ErrorIs(t, s.SetLevel("claude", id, MuteAll), ErrNoSession)
		require.ErrorIs(t, s.Seen("claude", id, Info{}), ErrNoSession)
		require.Equal(t, Notify, s.Level("claude", id))
	}
}

func TestDefaultAppliesToNewSessionsOnly(t *testing.T) {
	s, _ := newStore(t)
	require.NoError(t, s.SetDefaultLevel(Quiet))
	require.Equal(t, Quiet, s.DefaultLevel())
	require.NoError(t, s.Seen("claude", "a", Info{Name: "api-server"}))
	require.NoError(t, s.SetDefaultLevel(MuteAll))
	require.NoError(t, s.Seen("claude", "a", Info{Name: "api-server"}))
	require.Equal(t, Quiet, s.Level("claude", "a"))
	require.Equal(t, MuteAll, s.Level("claude", "b"))
	require.NoError(t, s.SetLevel("claude", "a", Notify))
	require.NoError(t, s.Seen("claude", "a", Info{}))
	require.Equal(t, Notify, s.Level("claude", "a"))
	require.Equal(t, MuteAll, s.Level("codex", "a")) // same ID, other provider: separate session
}

func TestInvalidLevelRejected(t *testing.T) {
	s, _ := newStore(t)
	require.Error(t, s.SetLevel("claude", "a", Level("loud")))
	require.Error(t, s.SetDefaultLevel(Level("")))
	require.Equal(t, Notify, s.Level("claude", "a"))
}

func TestDamagedStoreDelivers(t *testing.T) {
	s, root := newStore(t)
	require.NoError(t, s.SetDefaultLevel(MuteAll))
	require.NoError(t, s.Seen("claude", "a", Info{})) // start = mute_all
	require.NoError(t, s.SetLevel("claude", "a", MuteAll))
	key, err := Key("claude", "a")
	require.NoError(t, err)
	file := filepath.Join(root, "sessions", key+".level.json")
	for _, bad := range []string{`{`, `{"v":2,"level":"mute_all"}`, `{"v":1,"level":"loud"}`, strings.Repeat(" ", 5000)} {
		require.NoError(t, os.WriteFile(file, []byte(bad), 0600))
		require.Equal(t, Notify, s.Level("claude", "a"))
	}
	require.NoError(t, os.Remove(file))
	require.NoError(t, os.Mkdir(file, 0700)) // non-regular
	require.Equal(t, Notify, s.Level("claude", "a"))
	require.NoError(t, os.WriteFile(filepath.Join(root, "sessions", "default.json"), []byte(`{`), 0600))
	require.Equal(t, Notify, s.Level("claude", "never-seen"))
	require.Equal(t, Notify, s.DefaultLevel())
	var none *Store
	require.Equal(t, Notify, none.Level("claude", "a"))
}

func TestNilStore(t *testing.T) {
	var s *Store
	require.Equal(t, Notify, s.Level("claude", "a"))
	require.Equal(t, Notify, s.DefaultLevel())
	require.Error(t, s.Seen("claude", "a", Info{}))
	require.Error(t, s.SetLevel("claude", "a", Quiet))
	require.Error(t, s.SetLevelByKey(strings.Repeat("a", 64), Quiet))
	require.Error(t, s.SetDefaultLevel(Quiet))
	list, err := s.List(ListLimit)
	require.NoError(t, err)
	require.Empty(t, list)
}

func TestDamagedSeenFileIsLeftAlone(t *testing.T) {
	s, root := newStore(t)
	require.NoError(t, s.SetDefaultLevel(MuteAll))
	require.NoError(t, s.Seen("claude", "a", Info{}))
	key, err := Key("claude", "a")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "sessions", key+".seen.json"), []byte(`{`), 0600))
	require.Equal(t, Notify, s.Level("claude", "a"))
	require.Error(t, s.Seen("claude", "a", Info{})) // never overwritten with the current default
	require.Equal(t, Notify, s.Level("claude", "a"))
	list, err := s.List(ListLimit)
	require.NoError(t, err)
	require.Empty(t, list)
	require.NoError(t, s.SetLevel("claude", "a", Quiet))
	s.Now = func() time.Time { return time.Now().Add(2 * Retention) }
	list, err = s.List(ListLimit)
	require.NoError(t, err)
	require.Empty(t, list)
	require.FileExists(t, filepath.Join(root, "sessions", key+".level.json")) // a damaged session is never pruned
}

func TestStoreIsPrivate(t *testing.T) {
	s, root := newStore(t)
	require.Equal(t, Notify, s.Level("claude", "a"))
	require.Equal(t, Notify, s.DefaultLevel())
	list, err := s.List(ListLimit)
	require.NoError(t, err)
	require.Empty(t, list)
	require.NoDirExists(t, root)

	require.NoError(t, s.Seen("claude", "a", Info{}))
	require.NoError(t, s.SetLevel("claude", "a", Quiet))
	require.NoError(t, s.SetDefaultLevel(Quiet))
	require.NoError(t, installruntime.CheckPrivateControlRoot(root))
	require.NoError(t, installruntime.CheckPrivateControlRoot(filepath.Join(root, "sessions")))
	entries, err := os.ReadDir(filepath.Join(root, "sessions"))
	require.NoError(t, err)
	require.Len(t, entries, 4) // three documents and .lock; no temp files left behind
	for _, e := range entries {
		info, err := e.Info()
		require.NoError(t, err)
		if runtime.GOOS != "windows" { // Windows reports 0666; privacy is the DACL
			require.Equal(t, os.FileMode(0600), info.Mode().Perm(), e.Name())
		}
		data, err := os.ReadFile(filepath.Join(root, "sessions", e.Name()))
		require.NoError(t, err)
		require.NotContains(t, string(data), `"a"`) // no raw session ID
	}
}

func TestNameAndBranchAreCleaned(t *testing.T) {
	s, _ := newStore(t)
	require.NoError(t, s.Seen("claude", "a", Info{Name: "a\x00p\ni\x1b\u0085" + strings.Repeat("é", 200), Branch: strings.Repeat("<", 200)}))
	list, err := s.List(ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "api"+strings.Repeat("é", 125), list[0].Name)
	require.Equal(t, 128, utf8.RuneCountInString(list[0].Branch))
}

func TestPruneAndLimit(t *testing.T) {
	s, root := newStore(t)
	base := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	now := base
	s.Now = func() time.Time { return now }
	at := func(age time.Duration) { now = base.Add(-age) }
	const day = 24 * time.Hour

	at(31 * day)
	require.NoError(t, s.Seen("claude", "old", Info{Name: "old"}))
	require.NoError(t, s.SetLevel("claude", "old", Quiet))
	require.NoError(t, s.Seen("claude", "revived", Info{Name: "revived"}))
	at(29 * day)
	require.NoError(t, s.Seen("claude", "young", Info{Name: "young"}))
	require.NoError(t, s.SetLevel("claude", "revived", Quiet)) // recent change keeps it
	dir := filepath.Join(root, "sessions")
	unrelated := []string{"notes.txt", "abc.seen.json", strings.Repeat("a", 64) + ".other.json"}
	for _, name := range unrelated {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(`{}`), 0600))
	}

	at(0)
	list, err := s.List(ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.ElementsMatch(t, []string{"young", "revived"}, []string{list[0].Name, list[1].Name})
	old, err := Key("claude", "old")
	require.NoError(t, err)
	require.NoFileExists(t, filepath.Join(dir, old+".seen.json"))
	require.NoFileExists(t, filepath.Join(dir, old+".level.json"))
	for _, name := range unrelated {
		require.FileExists(t, filepath.Join(dir, name))
	}

	for i := 0; i < 60; i++ {
		now = base.Add(time.Duration(i+1) * time.Minute)
		require.NoError(t, s.Seen("codex", fmt.Sprint(i), Info{Name: fmt.Sprintf("s%02d", i)}))
	}
	list, err = s.List(ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 50)
	for i, got := range list {
		require.Equal(t, fmt.Sprintf("s%02d", 59-i), got.Name)
	}
}

func TestNewSessionDoesNotPrune(t *testing.T) {
	s, root := newStore(t)
	base := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	now := base.Add(-31 * 24 * time.Hour)
	s.Now = func() time.Time { return now }
	require.NoError(t, s.Seen("claude", "old", Info{}))
	now = base
	require.NoError(t, s.Seen("claude", "new", Info{})) // the hook path never prunes; List does
	old, err := Key("claude", "old")
	require.NoError(t, err)
	require.FileExists(t, filepath.Join(root, "sessions", old+".seen.json"))
}

func TestSeenKeepsKnownNameAndBranch(t *testing.T) {
	s, _ := newStore(t)
	require.NoError(t, s.Seen("claude", "a", Info{Name: "api", Branch: "main"}))
	require.NoError(t, s.Seen("claude", "a", Info{}))
	require.NoError(t, s.Seen("claude", "a", Info{Name: "web"}))
	list, err := s.List(ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "web", list[0].Name)
	require.Equal(t, "main", list[0].Branch)
}

func TestLevelOnlySessionListed(t *testing.T) {
	s, _ := newStore(t)
	require.NoError(t, s.SetLevel("codex", "a", SoundOff))
	key, err := Key("codex", "a")
	require.NoError(t, err)
	list, err := s.List(ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, key, list[0].Key)
	require.Equal(t, "codex", list[0].Provider)
	require.Empty(t, list[0].Name)
	require.Equal(t, SoundOff, list[0].Level)
	require.False(t, list[0].LastSeen.IsZero())

	require.NoError(t, s.SetLevelByKey(key, MuteAll))
	require.Equal(t, MuteAll, s.Level("codex", "a"))
}

func TestSetLevelByKeyNeedsListedSession(t *testing.T) {
	s, root := newStore(t)
	unlisted := strings.Repeat("a", 64)
	for _, key := range []string{unlisted, "", "default", "../" + unlisted, strings.ToUpper(unlisted)} {
		require.ErrorIs(t, s.SetLevelByKey(key, Quiet), ErrNoSession, key)
	}
	require.NoDirExists(t, root)
	require.NoError(t, s.Seen("claude", "a", Info{}))
	require.ErrorIs(t, s.SetLevelByKey(unlisted, Quiet), ErrNoSession)
	key, err := Key("claude", "a")
	require.NoError(t, err)
	require.Error(t, s.SetLevelByKey(key, Level("loud")))
	require.NoError(t, s.SetLevelByKey(key, Quiet))
	require.Equal(t, Quiet, s.Level("claude", "a"))
}

func TestConcurrentWriters(t *testing.T) {
	s, _ := newStore(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var slowest time.Duration
	var retried int // lock timeouts
	const maxRetries, timeCap = 10, 30 * time.Second
	began := time.Now()
	// Writers back to back keep the lock busy past lockWait, and it has no queue,
	// so one can lose every poll and time out. That bounded failure is retried,
	// as a caller would; no other error is. false means this writer must stop.
	write := func(call string, op func() error) bool {
		start := time.Now()
		err := op()
		retries := 0
		for ; errors.Is(err, context.DeadlineExceeded) && retries < maxRetries && time.Since(began) < timeCap; retries++ {
			err = op()
		}
		took := time.Since(start)
		mu.Lock()
		slowest = max(slowest, took)
		retried += retries
		mu.Unlock()
		return assert.NoError(t, err, "%s failed after %d retries in %s, %s into the run (caps: %d retries, %s for all writes)",
			call, retries, took, time.Since(began), maxRetries, timeCap) &&
			assert.Less(t, time.Since(began), timeCap, "writes ran past the time cap")
	}
	for i := 0; i < 8; i++ {
		wg.Add(3)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if !write("Seen", func() error { return s.Seen("claude", "a", Info{Name: "api-server"}) }) {
					return
				}
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if !write("SetLevel", func() error { return s.SetLevel("claude", "a", Quiet) }) {
					return
				}
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				assert.Contains(t, []Level{Notify, Quiet}, s.Level("claude", "a"))
			}
		}()
	}
	wg.Wait()
	t.Logf("contended run %s, slowest write %s (retries included), %d lock timeouts retried", time.Since(began), slowest, retried)
	// Alone, a call takes at least as long as it holds the lock.
	began = time.Now()
	require.NoError(t, s.Seen("claude", "a", Info{}))
	t.Logf("uncontended Seen %s", time.Since(began))
	began = time.Now()
	require.Equal(t, Quiet, s.Level("claude", "a"))
	t.Logf("uncontended Level %s", time.Since(began))
}

func TestForgetProviderRemovesOnlyThatProvider(t *testing.T) {
	var nilStore *Store
	n, err := nilStore.ForgetProvider("codex")
	require.NoError(t, err)
	require.Zero(t, n)
	s, root := newStore(t)
	n, err = s.ForgetProvider("codex")
	require.NoError(t, err)
	require.Zero(t, n)
	require.NoDirExists(t, root, "an absent store stays absent")

	require.NoError(t, s.SetDefaultLevel(Quiet))
	require.NoError(t, s.Seen("codex", "a", Info{Name: "a"}))
	require.NoError(t, s.SetLevel("codex", "b", MuteAll)) // level file only
	require.NoError(t, s.Seen("claude", "c", Info{Name: "c"}))
	n, err = s.ForgetProvider("codex")
	require.NoError(t, err)
	require.Equal(t, 2, n)
	list, err := s.List(ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "c", list[0].Name)
	require.Equal(t, Quiet, s.DefaultLevel())
}
