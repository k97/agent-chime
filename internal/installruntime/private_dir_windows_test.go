//go:build windows

package installruntime

import (
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func privateDirTestDescriptor(t *testing.T, path string) *windows.SECURITY_DESCRIPTOR {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd
}

func TestEnsurePrivateDirectoryCreatesOwnerOnlyChain(t *testing.T) {
	parent, _ := windowsTestDirectoryWithForeignACE(t, "OICI", 0x001200A9)
	path := filepath.Join(parent, "control", "sessions")
	if err := EnsurePrivateDirectory(path); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Dir(path), path} {
		sd := privateDirTestDescriptor(t, p)
		control, _, err := sd.Control()
		if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
			t.Fatalf("%s inherited its parent DACL: %v", p, err)
		}
		acl, _, err := sd.DACL()
		if err != nil || acl == nil {
			t.Fatalf("%s has no DACL: %v", p, err)
		}
		for i := uint32(0); i < uint32(acl.AceCount); i++ {
			var ace *windows.ACCESS_ALLOWED_ACE
			if err := windows.GetAce(acl, i, &ace); err != nil {
				t.Fatal(err)
			}
			if (*windows.SID)(unsafe.Pointer(&ace.SidStart)).IsWellKnown(windows.WinWorldSid) {
				t.Fatalf("%s grants Everyone access", p)
			}
		}
	}
	if err := EnsurePrivateDirectory(path); err != nil {
		t.Fatalf("existing private directory rejected: %v", err)
	}
}

func TestEnsurePrivateDirectoryNeverRepairs(t *testing.T) {
	path, _ := windowsTestDirectoryWithForeignACE(t, "OICI", windows.FILE_WRITE_DATA)
	before := privateDirTestDescriptor(t, path).String()
	if err := EnsurePrivateDirectory(path); err == nil {
		t.Fatal("foreign-writable directory accepted")
	}
	if after := privateDirTestDescriptor(t, path).String(); after != before {
		t.Fatalf("existing directory DACL changed: %s -> %s", before, after)
	}
}
