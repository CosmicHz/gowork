package holiday

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"gowork/internal/config"
)

func writeLocalFile(t *testing.T, name, body string) {
	t.Helper()
	dir, err := config.ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasEvent(events []cachedHolidayEvent, date, typ string) bool {
	for _, e := range events {
		if e.Date == date && e.Type == typ {
			return true
		}
	}
	return false
}

func countEvents(events []cachedHolidayEvent, date string) int {
	n := 0
	for _, e := range events {
		if e.Date == date {
			n++
		}
	}
	return n
}

func TestReadLocalHolidays(t *testing.T) {
	t.Run("可信文件", func(t *testing.T) {
		isolateCache(t)
		writeLocalFile(t, trustedHolidayFile, `
[[holiday]]
date = "2026-09-10"
name = "教师节"
type = "festival"

[[holiday]]
date = "2026-10-01"
name = "国庆节"
type = "rest"
days = 3

[[holiday]]
date = "bad"
name = "坏日期"
type = "rest"

[[holiday]]
date = "2026-11-11"
name = "未知类型"
type = "maybe"

[[holiday]]
date = "2026-12-24"
name = " 平安夜 "
type = "FESTIVAL"
`)

		got := trustedHolidayEvents()
		want := []cachedHolidayEvent{
			{Date: "2026-09-10", Name: "教师节", Type: "festival"},
			{Date: "2026-10-01", Name: "国庆节", Type: "rest"},
			{Date: "2026-10-02", Name: "国庆节", Type: "rest"},
			{Date: "2026-10-03", Name: "国庆节", Type: "rest"},
			{Date: "2026-12-24", Name: "平安夜", Type: "festival"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("trustedHolidayEvents = %+v, 想要 %+v", got, want)
		}
	})

	t.Run("后备文件", func(t *testing.T) {
		isolateCache(t)
		writeLocalFile(t, fallbackHolidayFile, `
[[holiday]]
date = "2026-12-24"
name = "平安夜"
type = "festival"
`)
		got := fallbackHolidayEvents()
		want := []cachedHolidayEvent{{Date: "2026-12-24", Name: "平安夜", Type: "festival"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("fallbackHolidayEvents = %+v, 想要 %+v", got, want)
		}
	})

	t.Run("文件缺失", func(t *testing.T) {
		isolateCache(t)
		if got := trustedHolidayEvents(); len(got) != 0 {
			t.Errorf("缺失文件时不应有事件：%+v", got)
		}
	})

	t.Run("TOML 损坏", func(t *testing.T) {
		isolateCache(t)
		writeLocalFile(t, trustedHolidayFile, `[[holiday`)
		if got := trustedHolidayEvents(); len(got) != 0 {
			t.Errorf("损坏文件时不应有事件：%+v", got)
		}
	})
}

func TestMergeForDisplay(t *testing.T) {
	t.Run("官方已有放假时跳过可信的放假", func(t *testing.T) {
		official := []cachedHolidayEvent{{Date: "2026-02-17", Name: "春节", Type: "rest"}}
		trusted := []cachedHolidayEvent{{Date: "2026-02-15", Name: "春节", Type: "rest"}}
		merged := mergeForDisplay(official, trusted, nil)
		if hasEvent(merged, "2026-02-15", "rest") {
			t.Errorf("官方已有春节放假，不应再出现可信的 02-15：%+v", merged)
		}
	})

	t.Run("官方只有节日时用可信的放假补齐", func(t *testing.T) {
		official := []cachedHolidayEvent{{Date: "2026-02-17", Name: "春节", Type: "festival"}}
		trusted := []cachedHolidayEvent{{Date: "2026-02-15", Name: "春节", Type: "rest"}}
		merged := mergeForDisplay(official, trusted, nil)
		if !hasEvent(merged, "2026-02-15", "rest") {
			t.Errorf("官方只有节日时应补上可信的放假：%+v", merged)
		}
	})

	t.Run("官方已有节日时跳过可信的节日", func(t *testing.T) {
		official := []cachedHolidayEvent{{Date: "2026-09-10", Name: "教师节", Type: "festival"}}
		trusted := []cachedHolidayEvent{{Date: "2026-09-10", Name: "教师节", Type: "festival"}}
		merged := mergeForDisplay(official, trusted, nil)
		if countEvents(merged, "2026-09-10") != 1 {
			t.Errorf("同一天的教师节不应重复：%+v", merged)
		}
	})

	t.Run("可信节日优先于内置预测", func(t *testing.T) {
		trusted := []cachedHolidayEvent{{Date: "2026-02-15", Name: "春节", Type: "festival"}}
		predicted := []cachedHolidayEvent{
			{Date: "2026-02-15", Name: "春节", Type: "rest"},
			{Date: "2026-02-14", Name: "春节", Type: "work"},
		}
		merged := mergeForDisplay(nil, trusted, predicted)
		if !hasEvent(merged, "2026-02-15", "festival") {
			t.Errorf("可信的春节节日应保留：%+v", merged)
		}
		if hasEvent(merged, "2026-02-15", "rest") || hasEvent(merged, "2026-02-14", "work") {
			t.Errorf("可信文件已声明春节，内置预测不应补进来：%+v", merged)
		}
	})
}

func TestMergeFallback(t *testing.T) {
	file := []cachedHolidayEvent{
		{Date: "2026-10-01", Name: "国庆节", Type: "rest"},
		{Date: "2026-10-02", Name: "国庆节", Type: "rest"},
		{Date: "2026-10-03", Name: "国庆节", Type: "rest"},
	}
	builtin := []cachedHolidayEvent{
		{Date: "2026-01-01", Name: "元旦", Type: "rest"},
		{Date: "2026-10-01", Name: "国庆节", Type: "rest"},
		{Date: "2026-10-02", Name: "国庆节", Type: "rest"},
		{Date: "2026-10-03", Name: "国庆节", Type: "rest"},
	}
	merged := mergeFallback(file, builtin)
	if len(merged) != 4 {
		t.Errorf("合并后事件数 = %d, 想要 4：%+v", len(merged), merged)
	}
	if !hasEvent(merged, "2026-01-01", "rest") {
		t.Errorf("内置的元旦应保留：%+v", merged)
	}
	if countEvents(merged, "2026-10-01") != 1 {
		t.Errorf("后备文件已覆盖国庆，不应重复：%+v", merged)
	}
}

func TestLoadEventsUsesLocalFilesWhenOffline(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.Local)
	writeLocalFile(t, trustedHolidayFile, `
[[holiday]]
date = "2026-12-24"
name = "平安夜"
type = "festival"
`)
	writeLocalFile(t, fallbackHolidayFile, `
[[holiday]]
date = "2026-12-25"
name = "圣诞节"
type = "festival"
`)
	stubTransport(t, func(*http.Request) (*http.Response, error) {
		return nil, io.EOF
	})

	events, ok := loadEvents(now)
	if !ok {
		t.Fatal("本地文件存在时不应返回失败")
	}
	if !hasEvent(events, "2026-12-24", "festival") {
		t.Errorf("网络失败时可信文件也应参与：%+v", events)
	}
	if !hasEvent(events, "2026-12-25", "festival") {
		t.Errorf("网络失败时应使用后备文件：%+v", events)
	}
}

func TestSummary(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.Local)
	writeTestCacheData(t, holidayCache{
		Version:   cacheVersion,
		Source:    sourcePrimary,
		FetchedAt: now,
		Events: []cachedHolidayEvent{
			{Date: "2026-12-22", Name: "冬至节", Type: "festival"},
			{Date: "2027-01-01", Name: "元旦", Type: "rest"},
		},
	})

	s := Summary(now)
	if !s.Festival.Known || s.Festival.Name != "冬至节" {
		t.Errorf("Festival = %+v, 想要 冬至节", s.Festival)
	}
	if !s.Vacation.Known || s.Vacation.Name != "元旦" {
		t.Errorf("Vacation = %+v, 想要 元旦", s.Vacation)
	}
	if s.Vacation.Days != 1 {
		t.Errorf("元旦放假天数 = %d, 想要 1", s.Vacation.Days)
	}
	if h := Next(now); h.Name != "元旦" {
		t.Errorf("Next = %q, 想要 元旦（放假日优先）", h.Name)
	}
}
