//go:build windows

package sessionquiet

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWriteWaitsOutAnOpenReaderButNotForever(t *testing.T) {
	s, root := newStore(t)
	require.NoError(t, s.SetLevel("claude", "a", MuteAll))
	key, err := Key("claude", "a")
	require.NoError(t, err)
	reader, err := os.Open(filepath.Join(root, "sessions", key+".level.json")) // shares no delete
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })

	started := time.Now()
	require.Error(t, s.SetLevel("claude", "a", Quiet))
	require.Less(t, time.Since(started), 10*collisionBudget)
	require.Equal(t, MuteAll, s.Level("claude", "a"))

	time.AfterFunc(collisionBudget/10, func() { _ = reader.Close() })
	require.NoError(t, s.SetLevel("claude", "a", Quiet))
	require.Equal(t, Quiet, s.Level("claude", "a"))
}
