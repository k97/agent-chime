package engine

import (
	"os/exec"
	"syscall"
)

// hideConsole keeps the console engine from flashing a window over the app.
func hideConsole(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
