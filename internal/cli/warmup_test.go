package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gowork/internal/config"
)

func runHolidayTestWorker() {
	dir := os.Getenv("GOWORK_TEST_HOLIDAY_GATE")
	http.DefaultTransport = stubTransport(func(r *http.Request) (*http.Response, error) {
		if err := os.WriteFile(filepath.Join(dir, "started"), nil, 0o600); err != nil {
			return nil, err
		}
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
				break
			}
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-tick.C:
			}
		}
		date := time.Now().AddDate(0, 0, 30).Format(time.DateOnly)
		body := fmt.Sprintf(`{"nearby":{"next":[{"date":%q,"events":[{"name":"FixtureHoliday","type":"solar_festival"}]}]}}`, date)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
}

func TestInteractiveHolidayWarmupDoesNotBlockExit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("APPDATA", dir)
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("GOWORK_TEST_HOLIDAY_PROCESS", "1")
	t.Setenv("GOWORK_TEST_HOLIDAY_GATE", dir)
	workspace := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cacheDir, err := config.CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-n", "-w", workspace)
	cmd.WaitDelay = 250 * time.Millisecond
	// CombinedOutput waits for EOF: this also tests that the worker doesn't
	// keep the UI caller's stdout/stderr pipes open after gowork has exited.
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "暂无缓存") {
		t.Fatalf("交互命令没有在释放网络前成功退出：%v\n%s", err, out)
	}
	waitFor := func(path string) []byte {
		t.Helper()
		for {
			if raw, err := os.ReadFile(path); err == nil {
				return raw
			}
			select {
			case <-ctx.Done():
				t.Fatalf("等待 %s：%v", path, ctx.Err())
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	waitFor(filepath.Join(dir, "started"))
	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if raw := waitFor(filepath.Join(cacheDir, "holiday-cache.json")); !strings.Contains(string(raw), "FixtureHoliday") {
		t.Fatalf("后台预热未写入预期节日：%s", raw)
	}
}
