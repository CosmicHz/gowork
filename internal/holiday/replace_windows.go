package holiday

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// Windows 读者暂时占用旧文件时，保留临时文件并重试替换。只在后台或显式 prepare 时等待。
func replaceCache(src, dst string) error {
	for attempt := 0; ; attempt++ {
		err := os.Rename(src, dst)
		if attempt == 5 || !(errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)) {
			return err
		}
		time.Sleep((10 * time.Millisecond) << attempt)
	}
}
