//go:build windows

package sessionquiet

import "github.com/777genius/agent-notifications/internal/installruntime"

func readFile(dir, name string) ([]byte, error) {
	return installruntime.ReadPrivateCacheDocument(dir, name, maxFileBytes)
}

// shortcut: no cache lock, so a write that collides with an open reader or
// writer fails and the caller reports it; add a lock if that shows up.
func writeFile(dir, name string, data []byte) error {
	return installruntime.WritePrivateCacheDocument(dir, name, data)
}

func removeFile(dir, name string) error { return installruntime.RemoveConfinedName(dir, name) }
