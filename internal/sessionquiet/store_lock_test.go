package sessionquiet

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStoreLockHelper is the other process of the held-lock tests.
func TestStoreLockHelper(t *testing.T) {
	root := os.Getenv("STORE_LOCK_ROOT")
	if root == "" {
		t.Skip("helper process only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	release, err := installruntime.Lock(ctx, filepath.Join(root, "sessions", ".lock"))
	require.NoError(t, err)
	defer release()
	fmt.Println("locked")
	time.Sleep(3 * time.Second)
}

// holdLock returns once another process holds the store's lock, for 3s.
func holdLock(t *testing.T, root string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestStoreLockHelper$")
	home := t.TempDir()
	cmd.Env = []string{"HOME=" + home, "USERPROFILE=" + home, "TMPDIR=" + home, "TMP=" + home, "TEMP=" + home, "STORE_LOCK_ROOT=" + root}
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "locked\n", line)
	return cmd
}

func TestHeldLockBoundsReadersAndWriters(t *testing.T) {
	s, root := newStore(t)
	require.NoError(t, s.SetLevel("claude", "a", Quiet))

	cmd := holdLock(t, root)

	started := time.Now()
	assert.EqualError(t, s.SetLevel("claude", "a", Quiet), "Another Agent Chime process is using the session list. Try again.")
	assert.Less(t, time.Since(started), lockWait+500*time.Millisecond)
	started = time.Now()
	assert.Equal(t, Notify, s.Level("claude", "a")) // not the stored Quiet
	assert.Less(t, time.Since(started), readWait+200*time.Millisecond)

	require.NoError(t, cmd.Wait())
	require.NoError(t, s.SetLevel("claude", "a", MuteAll))
	require.Equal(t, MuteAll, s.Level("claude", "a"))
}

func TestHeldLockMakesListFailPromptly(t *testing.T) {
	s, root := newStore(t)
	for i := range 5 {
		require.NoError(t, s.Seen("claude", fmt.Sprint(i), Info{}))
	}
	cmd := holdLock(t, root)

	started := time.Now()
	list, err := s.List(ListLimit)
	assert.Less(t, time.Since(started), readWait+200*time.Millisecond)
	assert.EqualError(t, err, "Another Agent Chime process is using the session list. Try again.") // not an empty page
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, list)

	require.NoError(t, cmd.Wait())
	list, err = s.List(ListLimit)
	require.NoError(t, err)
	require.Len(t, list, 5)
}
