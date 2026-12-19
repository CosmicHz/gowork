package holiday

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClaimFetchCooldown(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	release, err := claimFetch(now)
	if err != nil {
		t.Fatalf("首次领取应成功：%v", err)
	}
	release()

	if _, err := claimFetch(now.Add(time.Minute)); !errors.Is(err, ErrFetchBusy) {
		t.Fatalf("冷却期内应返回 ErrFetchBusy，得到 %v", err)
	}

	release, err = claimFetch(now.Add(fetchCooldown))
	if err != nil {
		t.Fatalf("冷却结束应可再次领取：%v", err)
	}
	release()
}

func TestClaimFetchHeldByOther(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	release, err := claimFetch(now)
	if err != nil {
		t.Fatalf("首次领取应成功：%v", err)
	}
	defer release()

	// 冷却期已过，但锁仍被持有：另一个进程同样拿不到资格。
	if _, err := claimFetch(now.Add(2 * fetchCooldown)); !errors.Is(err, ErrFetchBusy) {
		t.Fatalf("锁被持有时应返回 ErrFetchBusy，得到 %v", err)
	}
}

func TestClaimFetchIgnoresBrokenStamp(t *testing.T) {
	isolateCache(t)
	path, err := stampPath()
	if err != nil {
		t.Fatalf("取时间戳路径失败：%v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败：%v", err)
	}
	if err := os.WriteFile(path, []byte("not-a-time"), 0o600); err != nil {
		t.Fatalf("写坏时间戳失败：%v", err)
	}

	release, err := claimFetch(time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatalf("时间戳损坏时应视为可抓取：%v", err)
	}
	release()
}
