//go:build !windows

package installruntime

// EnsurePrivateDirectory creates path (and missing parents) owner-only, then
// verifies it. It never loosens or repairs an existing directory.
func EnsurePrivateDirectory(path string) error {
	if err := ensureDir(path, 0700); err != nil {
		return err
	}
	return privateDirectory(path)
}
