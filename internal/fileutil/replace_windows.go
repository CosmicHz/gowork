package fileutil

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// replaceFile 用 src 覆盖 dst。目标被占用时会短暂重试（最长约 0.6 秒），仍失败则返回错误。
func replaceFile(src, dst string) error {
	for attempt := 0; ; attempt++ {
		err := os.Rename(src, dst)
		if attempt == 5 || !(errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)) {
			return err
		}
		time.Sleep((10 * time.Millisecond) << attempt)
	}
}
