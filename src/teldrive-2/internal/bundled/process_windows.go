//go:build windows

package bundled

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// prepareChild keeps a console helper (pg_ctl, initdb, the single-user backend)
// from opening a console window when the caller is a GUI-subsystem program.
// Windows would otherwise give the helper a fresh visible console; closing that
// window sends Ctrl+Close to PostgreSQL and stops the database under the user.
func prepareChild(command *exec.Cmd, windowless bool) {
	if !windowless {
		return
	}
	command.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
