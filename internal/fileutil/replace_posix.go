//go:build !windows

package fileutil

import "os"

// replaceFile 用 src 覆盖 dst。
func replaceFile(src, dst string) error { return os.Rename(src, dst) }
