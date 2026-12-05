package holiday

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func detachWorker(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
}

func tryLock(f *os.File) bool {
	// Lock a byte past the stamp: Windows byte-range locking also affects I/O.
	o := windows.Overlapped{Offset: 128}
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &o) == nil
}
