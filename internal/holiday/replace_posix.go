//go:build !windows

package holiday

import "os"

func replaceCache(src, dst string) error { return os.Rename(src, dst) }
