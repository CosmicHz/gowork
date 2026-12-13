// Package fileutil 负责文件的原子替换写入。
package fileutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// WriteFileAtomic 把 data 原子写入 path：先写同目录临时文件，再替换目标。
// 中途失败不会留下半个文件，并发读者也不会看到未写完的内容。
func WriteFileAtomic(path string, data []byte, perm fs.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".gowork-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // 替换成功后这次删除因文件已不存在而失败，忽略即可

	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	if err := os.Chmod(f.Name(), perm); err != nil {
		return err
	}
	return replaceFile(f.Name(), path)
}
