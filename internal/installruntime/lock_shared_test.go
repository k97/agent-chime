package installruntime

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLockSharedExistingCreatesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	release, err := LockSharedExisting(ctx, filepath.Join(dir, ".lock"))
	if err == nil {
		release()
	}
	if !errors.Is(err, fs.ErrNotExist) { // session-store readers rely on this
		t.Fatalf("absent lock: %v", err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("shared lock created state: %v", err)
	}
}
