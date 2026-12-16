package tools

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW: a GUI app starting a console program
// would otherwise flash a console window for every git and gh call.
const createNoWindow = 0x08000000

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
