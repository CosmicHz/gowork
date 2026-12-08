package holiday

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// WarmupArg is a private, exact-argv entry point for the one-shot worker.
const WarmupArg = "--__gowork-holiday-warmup"

const retryInterval = 15 * time.Minute

// Warmup starts a quiet worker when the cache needs refreshing. It never waits
// for the worker, and the worker does not inherit the terminal or output pipes.
func Warmup(now time.Time) {
	scheduleWarmup(now, func() {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		cmd := exec.Command(exe, WarmupArg)
		detachWorker(cmd)
		if cmd.Start() == nil {
			// Reap if the caller outlives the helper, without holding up CLI exit.
			go func() { _ = cmd.Wait() }()
		}
	})
}

func scheduleWarmup(now time.Time, start func()) {
	if _, ok := usableCache(now); ok {
		return
	}
	path, err := cachePath()
	if err != nil {
		return
	}
	if claimAttempt(filepath.Join(filepath.Dir(path), "holiday-warmup.stamp"), now) {
		start()
	}
}

var attemptMu sync.Mutex // AIX record locks distinguish processes, not goroutines.

// The stable file is locked only while claiming a retry slot, not during the
// network request. A failed start or a killed worker still leaves a cooldown;
// the OS releases the lock when the file handle closes or the process exits.
func claimAttempt(path string, now time.Time) bool {
	if !attemptMu.TryLock() {
		return false
	}
	defer attemptMu.Unlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if !tryLock(f) {
		return false
	}
	var stamp [len(time.DateTime)]byte
	if _, err := f.ReadAt(stamp[:], 0); err == nil {
		if last, err := time.Parse(time.DateTime, string(stamp[:])); err == nil && now.Sub(last) < retryInterval && !last.After(now) {
			return false
		}
	}
	_, err = f.WriteAt([]byte(now.UTC().Format(time.DateTime)), 0)
	return err == nil
}
