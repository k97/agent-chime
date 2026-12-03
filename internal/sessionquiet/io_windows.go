//go:build windows

package sessionquiet

import (
	"errors"
	"time"

	"golang.org/x/sys/windows"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

const collisionBudget = 500 * time.Millisecond

// retryCollision repeats an operation that met another process's open handle: a
// file cannot be replaced while it is read, nor read while it is being replaced.
// shortcut: no cache lock, so one file operation gives up after collisionBudget
// (500ms, which a persistent access denial also costs); take a lock if real
// contention ever outlasts it.
func retryCollision(operation func() error) error {
	deadline := time.Now().Add(collisionBudget)
	for delay := time.Millisecond; ; delay = min(2*delay, 8*time.Millisecond) {
		err := operation()
		collided := errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
		if !collided || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(delay)
	}
}

func readFile(dir, name string) ([]byte, error) {
	var data []byte
	err := retryCollision(func() (err error) {
		data, err = installruntime.ReadPrivateCacheDocument(dir, name, maxFileBytes)
		return err
	})
	return data, err
}

// A failed publication leaves the previous document, so repeating it is safe.
func writeFile(dir, name string, data []byte) error {
	return retryCollision(func() error { return installruntime.WritePrivateCacheDocument(dir, name, data) })
}

func removeFile(dir, name string) error { return installruntime.RemoveConfinedName(dir, name) }
