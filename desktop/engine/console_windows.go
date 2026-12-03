package engine

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW, which package syscall does not export.
const createNoWindow = 0x08000000

// hideConsole keeps the console engine from flashing a window over the app.
// HideWindow alone still creates a console and only asks for its window to start
// hidden, which the console host may not honour. CREATE_NO_WINDOW creates no
// console window at all; HideWindow covers anything else the engine would show.
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
