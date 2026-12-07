//go:build !windows

package sessionquiet

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// readFile reads a bounded regular file without following a link or blocking on
// a pipe. The caller has verified that dir is private.
func readFile(dir, name string) ([]byte, error) {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileBytes {
		return nil, errInvalid
	}
	return data, nil
}

// writeFile publishes by rename so readers never see a partial file.
// shortcut: no fsync on the delivery path; a file damaged by a crash reads as
// Notify. Add it if levels must survive power loss.
func writeFile(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, ".tmp-*") // 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // fails harmlessly after the rename
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

func removeFile(dir, name string) error { return os.Remove(filepath.Join(dir, name)) }
