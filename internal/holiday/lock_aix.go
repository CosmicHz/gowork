package holiday

import (
	"os"

	"golang.org/x/sys/unix"
)

// AIX 提供进程级记录锁；同进程内的竞争由 claimAttempt 串行处理。
func tryLock(f *os.File) bool {
	lock := unix.Flock_t{Type: unix.F_WRLCK, Whence: 0, Start: 0, Len: 0}
	return unix.FcntlFlock(f.Fd(), unix.F_SETLK, &lock) == nil
}
