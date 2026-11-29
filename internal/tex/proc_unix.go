//go:build unix

package tex

import (
	"os/exec"
	"syscall"
)

// killGroup runs the command in its own process group and stops the whole
// group on cancel, so latexmk's child runs stop with it.
func killGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
