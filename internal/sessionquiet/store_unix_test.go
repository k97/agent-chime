//go:build !windows

package sessionquiet

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSymlinkedLevelFileDelivers(t *testing.T) {
	s, root := newStore(t)
	require.NoError(t, s.SetLevel("claude", "a", MuteAll))
	key, err := Key("claude", "a")
	require.NoError(t, err)
	file := filepath.Join(root, "sessions", key+".level.json")
	target := filepath.Join(t.TempDir(), "level.json")
	require.NoError(t, os.Rename(file, target))
	require.NoError(t, os.Symlink(target, file))
	require.Equal(t, Notify, s.Level("claude", "a"))
}

func TestSharedSessionsDirectoryIsNotTrusted(t *testing.T) {
	s, root := newStore(t)
	require.NoError(t, s.SetLevel("claude", "a", MuteAll))
	dir := filepath.Join(root, "sessions")
	require.NoError(t, os.Chmod(dir, 0777))
	require.Equal(t, Notify, s.Level("claude", "a"))
	require.Error(t, s.SetLevel("claude", "a", Quiet))
	require.Error(t, s.Seen("claude", "a", Info{}))
	_, err := s.List(ListLimit)
	require.Error(t, err)
	info, err := os.Stat(dir)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0777), info.Mode().Perm()) // never repaired
}
