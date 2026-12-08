//go:build !windows

package holiday

import (
	"os/exec"
	"syscall"
)

func detachWorker(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
