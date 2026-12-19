package holiday

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gowork/internal/platform"
)

// fetchCooldown 是两次自动抓取之间的最小间隔；抓取失败同样计入冷却，
// 避免断网时每开一个终端都去请求接口。
const fetchCooldown = 5 * time.Minute

// ErrFetchBusy 表示别的进程正在抓取，或刚抓取过仍在冷却期内。
var ErrFetchBusy = errors.New("已有进程在刷新节假日缓存")

// claimFetch 尝试领取一次抓取资格。拿到时返回 release（必须调用）；
// 冷却期内或别的进程持锁时返回 ErrFetchBusy。
// 锁覆盖「判断缓存是否可用 + 抓取 + 写缓存」这一整段，避免并发重复请求。
func claimFetch(now time.Time) (release func(), err error) {
	path, err := stampPath()
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	unlock, ok, err := platform.TryLockFile(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !ok {
		_ = f.Close()
		return nil, ErrFetchBusy
	}
	release = func() {
		unlock()
		_ = f.Close()
	}
	if last, ok := readStamp(f); ok && now.Sub(last) < fetchCooldown {
		release()
		return nil, ErrFetchBusy
	}
	writeStamp(f, now)
	return release, nil
}

// stampPath 返回冷却时间戳文件的位置，与缓存同目录。
func stampPath() (string, error) {
	path, err := cachePath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "holiday-fetch.stamp"), nil
}

// readStamp 读取上次抓取时间；内容缺失或格式不对时返回 false（视为已过期）。
func readStamp(f *os.File) (time.Time, bool) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return time.Time{}, false
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return time.Time{}, false
	}
	ts, err := time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	if err != nil {
		return time.Time{}, false
	}
	return ts, true
}

// writeStamp 记录本次抓取时间；写失败不影响本次抓取。
func writeStamp(f *os.File, now time.Time) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return
	}
	_ = f.Truncate(0)
	_, _ = f.WriteString(now.Format(time.RFC3339))
}
