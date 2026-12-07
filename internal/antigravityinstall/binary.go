package antigravityinstall

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"errors"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

// binaryName has no Windows entry: the hook command is POSIX shell only.
func binaryName(goos, goarch string) (string, bool) {
	if (goos == "linux" || goos == "darwin") && (goarch == "amd64" || goarch == "arm64") {
		return "claude-notifications-" + goos + "-" + goarch, true
	}
	return "", false
}

func readBinary(path, goos, goarch string) ([]byte, uint32, error) {
	data, id, err := readBounded(path, 32<<20)
	if err != nil || !id.Exists || id.Mode&0111 == 0 || !installruntime.WriterCompatible(data) {
		return nil, 0, errors.New("bounded executable with managed writer protocol required")
	}
	valid := false
	switch goos {
	case "linux":
		f, err := elf.NewFile(bytes.NewReader(data))
		if err == nil {
			valid = f.Class == elf.ELFCLASS64 && ((goarch == "amd64" && f.Machine == elf.EM_X86_64) || (goarch == "arm64" && f.Machine == elf.EM_AARCH64))
			_ = f.Close()
		}
	case "darwin":
		f, err := macho.NewFile(bytes.NewReader(data))
		if err == nil {
			valid = (goarch == "amd64" && f.Cpu == macho.CpuAmd64) || (goarch == "arm64" && f.Cpu == macho.CpuArm64)
			_ = f.Close()
		}
	}
	if !valid {
		return nil, 0, errors.New("binary format or architecture does not match Antigravity target")
	}
	return data, id.Mode &^ 0022, nil
}
