//go:build windows

package installruntime

import (
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// EnsurePrivateDirectory creates path (and missing parents) owner-only, then
// verifies it. It never loosens or repairs an existing directory.
func EnsurePrivateDirectory(path string) error {
	if err := createPrivateDirectories(filepath.Clean(path)); err != nil {
		return err
	}
	return privateDirectory(path)
}

// The private DACL is part of the create call; MkdirAll would inherit the
// parent's and leave a window before it could be tightened.
func createPrivateDirectories(path string) error {
	_, err := os.Lstat(path)
	if !os.IsNotExist(err) {
		return err
	}
	if parent := filepath.Dir(path); parent != path {
		if err := createPrivateDirectories(parent); err != nil {
			return err
		}
	}
	sd, err := privateWindowsSecurityDescriptor(true)
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	err = windows.CreateDirectory(name, &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	})
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil
	}
	return err
}
