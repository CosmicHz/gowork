//go:build !windows && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package platform

import "os"

// TryLockFile 在未适配的平台上不做跨进程互斥，调用方仍需依赖冷却时间戳去重。
func TryLockFile(f *os.File) (release func(), ok bool, err error) {
	return func() {}, true, nil
}
