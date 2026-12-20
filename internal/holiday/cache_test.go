package holiday

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// isolateCache 把用户配置与缓存目录指到临时目录，避免读写真实文件。
func isolateCache(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("LOCALAPPDATA", dir)
}

func writeTestCache(t *testing.T, version int, events []cachedHolidayEvent) {
	t.Helper()
	writeTestCacheData(t, holidayCache{Version: version, Source: sourcePrimary, Events: events})
}

// writeTestCacheData 写入一份完整缓存，供需要指定来源或抓取时间的用例使用。
func writeTestCacheData(t *testing.T, c holidayCache) {
	t.Helper()
	path, err := cachePath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// stubAPI 替换默认 Transport，让 fetch 拿到固定的响应。
func stubAPI(t *testing.T, status int, body string) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = old })
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// stubTransport 用给定函数替换默认 Transport，供需要按 URL 分支的用例使用。
func stubTransport(t *testing.T, fn func(*http.Request) (*http.Response, error)) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(fn)
	t.Cleanup(func() { http.DefaultTransport = old })
}

// jsonResponse 构造一个固定的 HTTP 响应。
func jsonResponse(r *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}
}

func TestCachedHolidayMargin(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	event := func(days int, name, typ string) cachedHolidayEvent {
		return cachedHolidayEvent{
			Date: now.AddDate(0, 0, days).Format(time.DateOnly),
			Name: name,
			Type: typ,
		}
	}

	cases := []struct {
		desc     string
		events   []cachedHolidayEvent
		margin   time.Duration
		want     bool
		wantName string
	}{
		{"覆盖期充足", []cachedHolidayEvent{event(30, "测试节", "festival")}, prepareMargin, true, "测试节"},
		{"刚好超过剩余期下限", []cachedHolidayEvent{event(8, "测试节", "festival")}, prepareMargin, true, "测试节"},
		{"等于剩余期下限", []cachedHolidayEvent{event(7, "测试节", "festival")}, prepareMargin, false, ""},
		{"快用完", []cachedHolidayEvent{event(3, "测试节", "festival")}, prepareMargin, false, ""},
		{"不要求剩余期时仍可用", []cachedHolidayEvent{event(3, "测试节", "festival")}, 0, true, "测试节"},
		{
			desc:     "覆盖期看最晚事件而不是下一个节日",
			events:   []cachedHolidayEvent{event(1, "近期节", "festival"), event(30, "远期节", "festival")},
			margin:   prepareMargin,
			want:     true,
			wantName: "近期节",
		},
		{
			desc:     "节日也计入覆盖期",
			events:   []cachedHolidayEvent{event(3, "近期放假", "rest"), event(60, "远期节日", "festival")},
			margin:   prepareMargin,
			want:     true,
			wantName: "近期放假",
		},
	}

	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			isolateCache(t)
			writeTestCache(t, cacheVersion, c.events)
			h, ok := cachedHoliday(now, c.margin)
			if ok != c.want {
				t.Errorf("cachedHoliday = %v, 想要 %v", ok, c.want)
			}
			if ok && h.Name != c.wantName {
				t.Errorf("Name = %q, 想要 %q", h.Name, c.wantName)
			}
		})
	}
}

func TestCachedHolidayRejectsBrokenCache(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)

	t.Run("版本不符", func(t *testing.T) {
		isolateCache(t)
		writeTestCache(t, cacheVersion-1, []cachedHolidayEvent{{
			Date: now.AddDate(0, 0, 30).Format(time.DateOnly), Name: "测试节", Type: "festival",
		}})
		if _, ok := cachedHoliday(now, 0); ok {
			t.Error("版本不符的缓存应当被丢弃")
		}
	})

	t.Run("JSON 损坏", func(t *testing.T) {
		isolateCache(t)
		path, err := cachePath()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ok := cachedHoliday(now, 0); ok {
			t.Error("损坏的缓存应当被丢弃")
		}
	})

	t.Run("没有未来节日", func(t *testing.T) {
		isolateCache(t)
		writeTestCache(t, cacheVersion, []cachedHolidayEvent{{
			Date: now.AddDate(0, 0, -1).Format(time.DateOnly), Name: "测试节", Type: "festival",
		}})
		if _, ok := cachedHoliday(now, 0); ok {
			t.Error("全部过期的缓存应当被丢弃")
		}
	})
}

func TestPrepareReusesUsableCache(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	writeTestCache(t, cacheVersion, []cachedHolidayEvent{{
		Date: now.AddDate(0, 0, 30).Format(time.DateOnly), Name: "国庆节", Type: "rest",
	}})

	// 不应发起请求；一旦请求就直接让用例失败。
	old := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("缓存可用时不应请求接口")
		return nil, io.EOF
	})
	t.Cleanup(func() { http.DefaultTransport = old })

	h, refreshed, err := Prepare(now)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if refreshed {
		t.Error("缓存可用时不应重新抓取")
	}
	if h.Name != "国庆节" {
		t.Errorf("Name = %q, 想要 国庆节", h.Name)
	}
}

func TestPrepareRefreshesExpiringCache(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	// 只剩今天，剩余覆盖期不足。
	writeTestCache(t, cacheVersion, []cachedHolidayEvent{{
		Date: now.Format(time.DateOnly), Name: "测试节", Type: "festival",
	}})
	stubAPI(t, http.StatusOK, `{
		"days": [{"date": "2026-09-29"}],
		"nearby": {"next": [
			{"date": "2026-10-01", "events": [{"name": "国庆节", "type": "legal_rest"}]},
			{"date": "2026-10-02", "events": [{"name": "国庆节", "type": "legal_rest"}]}
		]}
	}`)

	h, refreshed, err := Prepare(now)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if !refreshed {
		t.Error("缓存快用完时应当重新抓取")
	}
	if h.Name != "国庆节" || h.Days != 2 {
		t.Errorf("Prepare = %q / %d 天, 想要 国庆节 / 2 天", h.Name, h.Days)
	}

	c, err := loadCache()
	if err != nil {
		t.Fatalf("重新抓取后应当写入缓存：%v", err)
	}
	if len(c.Events) == 0 || c.Events[0].Name != "国庆节" {
		t.Errorf("缓存内容 = %+v, 想要包含 国庆节", c.Events)
	}
}

func TestPrepareFetchError(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	writeTestCache(t, cacheVersion, []cachedHolidayEvent{{
		Date: now.Format(time.DateOnly), Name: "测试节", Type: "festival",
	}})
	stubAPI(t, http.StatusInternalServerError, `{}`)

	if _, refreshed, err := Prepare(now); err == nil || refreshed {
		t.Errorf("接口失败时应当返回错误且不标记刷新，得到 refreshed=%v, err=%v", refreshed, err)
	}
}

func TestNextFallsBackToHolidayCN(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	stubTransport(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "uapis.cn" {
			return nil, io.EOF
		}
		if strings.HasSuffix(r.URL.Path, "/2026.json") {
			return jsonResponse(r, http.StatusOK, `{"days":[
				{"name":"国庆节","date":"2026-10-01","isOffDay":true},
				{"name":"国庆节","date":"2026-10-02","isOffDay":true},
				{"name":"国庆节","date":"2026-10-03","isOffDay":true},
				{"name":"国庆节","date":"2026-10-10","isOffDay":false}
			]}`), nil
		}
		return jsonResponse(r, http.StatusNotFound, `{}`), nil
	})

	h := Next(now)
	if h.Name != "国庆节" || h.Days != 3 {
		t.Errorf("Next = %q / %d 天, 想要 国庆节 / 3 天", h.Name, h.Days)
	}

	c, err := loadCache()
	if err != nil {
		t.Fatalf("loadCache: %v", err)
	}
	if c.Source != sourceHolidayCN {
		t.Errorf("缓存来源 = %q, 想要 %q", c.Source, sourceHolidayCN)
	}
	if !c.FetchedAt.Equal(now) {
		t.Errorf("抓取时间 = %v, 想要 %v", c.FetchedAt, now)
	}
}

func TestNextFallsBackToLocalRules(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	stubTransport(t, func(*http.Request) (*http.Response, error) {
		return nil, io.EOF
	})

	h := Next(now)
	if h.Name != "元旦" || h.Days != 3 {
		t.Errorf("Next = %+v, 想要本地规则里的元旦 / 3 天", h)
	}

	c, err := loadCache()
	if err != nil {
		t.Fatalf("loadCache: %v", err)
	}
	if c.Source != sourceLocal {
		t.Errorf("缓存来源 = %q, 想要 %q", c.Source, sourceLocal)
	}
}

func TestNextIgnoresOldLocalCache(t *testing.T) {
	now := time.Date(2026, 4, 30, 10, 0, 0, 0, time.Local)
	for _, age := range []time.Duration{0, 2 * time.Hour} {
		t.Run(age.String(), func(t *testing.T) {
			isolateCache(t)
			writeTestCacheData(t, holidayCache{
				Version:   5,
				Source:    sourceLocal,
				FetchedAt: now.Add(-age),
				Events: []cachedHolidayEvent{
					{Date: "2026-05-01", Name: "劳动节", Type: "rest"},
					{Date: "2026-10-01", Name: "国庆节", Type: "rest"},
				},
			})
			stubTransport(t, func(*http.Request) (*http.Response, error) {
				return nil, io.EOF
			})

			if h := Next(now); h.Name != "端午节" {
				t.Errorf("Next = %+v, 想要跳过旧缓存并显示端午节", h)
			}
		})
	}
}

func TestNextUsesStaleCacheBeforeLocalRules(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	writeTestCacheData(t, holidayCache{
		Version:   cacheVersion,
		Source:    sourceHolidayCN,
		FetchedAt: now.Add(-48 * time.Hour),
		Events: []cachedHolidayEvent{{
			Date: "2026-12-25", Name: "测试节", Type: "rest",
		}},
	})
	stubTransport(t, func(*http.Request) (*http.Response, error) {
		return nil, io.EOF
	})

	h := Next(now)
	if h.Name != "测试节" {
		t.Errorf("Name = %q, 想要复用过期缓存里的 测试节", h.Name)
	}

	c, err := loadCache()
	if err != nil {
		t.Fatalf("loadCache: %v", err)
	}
	if !c.FetchedAt.Equal(now) {
		t.Errorf("复用过期缓存后应刷新时间戳，得到 %v，想要 %v", c.FetchedAt, now)
	}
}

func TestFreshCacheWindows(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	events := []cachedHolidayEvent{{
		Date: now.AddDate(0, 0, 5).Format(time.DateOnly), Name: "测试节", Type: "festival",
	}}

	cases := []struct {
		desc      string
		source    string
		fetchedAt time.Time
		want      bool
	}{
		{"主接口缓存不过期", sourcePrimary, now.Add(-1000 * time.Hour), true},
		{"holiday-cn 未到 24 小时", sourceHolidayCN, now.Add(-23 * time.Hour), true},
		{"holiday-cn 超过 24 小时", sourceHolidayCN, now.Add(-25 * time.Hour), false},
		{"本地规则未到 1 小时", sourceLocal, now.Add(-30 * time.Minute), true},
		{"本地规则超过 1 小时", sourceLocal, now.Add(-2 * time.Hour), false},
	}

	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			isolateCache(t)
			writeTestCacheData(t, holidayCache{
				Version:   cacheVersion,
				Source:    c.source,
				FetchedAt: c.fetchedAt,
				Events:    events,
			})
			if _, ok := cachedHoliday(now, 0); ok != c.want {
				t.Errorf("cachedHoliday = %v, 想要 %v", ok, c.want)
			}
		})
	}
}

func TestHolidayCNIgnoresWorkdays(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	stubTransport(t, func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/2026.json") {
			return jsonResponse(r, http.StatusOK, `{"days":[
				{"name":"国庆节","date":"2026-10-01","isOffDay":true},
				{"name":"国庆节","date":"2026-10-02","isOffDay":true},
				{"name":"国庆节","date":"2026-10-10","isOffDay":false}
			]}`), nil
		}
		return jsonResponse(r, http.StatusOK, `{"days":[
			{"name":"元旦","date":"2027-01-01","isOffDay":true}
		]}`), nil
	})

	events, err := holidayCNEvents(context.Background(), now)
	if err != nil {
		t.Fatalf("holidayCNEvents: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("事件数 = %d, 想要 3：%+v", len(events), events)
	}
	for _, e := range events {
		if e.Date == "2026-10-10" {
			t.Error("调休上班日不应写入事件列表")
		}
		if e.Type != "rest" {
			t.Errorf("%s 的类型 = %q, 想要 rest", e.Date, e.Type)
		}
	}
}

func TestHolidayCNToleratesMissingYear(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	stubTransport(t, func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/2026.json") {
			return jsonResponse(r, http.StatusNotFound, `{}`), nil
		}
		return jsonResponse(r, http.StatusOK, `{"days":[
			{"name":"元旦","date":"2027-01-01","isOffDay":true}
		]}`), nil
	})

	events, err := holidayCNEvents(context.Background(), now)
	if err != nil {
		t.Fatalf("次年文件可用时不应报错：%v", err)
	}
	if len(events) != 1 || events[0].Date != "2027-01-01" {
		t.Errorf("事件 = %+v, 想要只有 2027-01-01", events)
	}
}

func TestHolidayCNBothYearsFail(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	stubAPI(t, http.StatusInternalServerError, `{}`)

	if _, err := holidayCNEvents(context.Background(), now); err == nil {
		t.Error("两个年份都失败时应当返回错误")
	}
}

func TestPrepareFallsBackToHolidayCN(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	// 只剩今天，覆盖期不足，prepare 需要刷新。
	writeTestCache(t, cacheVersion, []cachedHolidayEvent{{
		Date: now.Format(time.DateOnly), Name: "测试节", Type: "festival",
	}})
	stubTransport(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "uapis.cn" {
			return nil, io.EOF
		}
		if strings.HasSuffix(r.URL.Path, "/2026.json") {
			return jsonResponse(r, http.StatusOK, `{"days":[
				{"name":"国庆节","date":"2026-10-01","isOffDay":true},
				{"name":"国庆节","date":"2026-10-02","isOffDay":true},
				{"name":"国庆节","date":"2026-10-03","isOffDay":true}
			]}`), nil
		}
		return jsonResponse(r, http.StatusNotFound, `{}`), nil
	})

	h, refreshed, err := Prepare(now)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if !refreshed || h.Name != "国庆节" || h.Days != 3 {
		t.Errorf("Prepare = %+v, refreshed=%v, 想要刷新到国庆节 / 3 天", h, refreshed)
	}

	c, err := loadCache()
	if err != nil {
		t.Fatalf("loadCache: %v", err)
	}
	if c.Source != sourceHolidayCN {
		t.Errorf("缓存来源 = %q, 想要 %q", c.Source, sourceHolidayCN)
	}
}

func TestPrepareRefreshesLocalCache(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local)
	writeTestCacheData(t, holidayCache{
		Version:   cacheVersion,
		Source:    sourceLocal,
		FetchedAt: now,
		Events: []cachedHolidayEvent{{
			Date: "2027-01-01", Name: "元旦", Type: "rest",
		}},
	})
	// 本地规则只是显示兜底：即使缓存新鲜，prepare 也应尝试联网。
	stubAPI(t, http.StatusInternalServerError, `{}`)

	if _, refreshed, err := Prepare(now); err == nil || refreshed {
		t.Errorf("本地规则缓存不应让 prepare 跳过联网，得到 refreshed=%v, err=%v", refreshed, err)
	}
}

func TestPredictedEvents(t *testing.T) {
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.Local)
	events := predictedEvents(now)

	rest := make(map[string]string)
	work := make(map[string]string)
	festival := make(map[string]string)
	for _, e := range events {
		switch e.Type {
		case "rest":
			rest[e.Date] = e.Name
		case "work":
			work[e.Date] = e.Name
		case "festival":
			festival[e.Date] = e.Name
		default:
			t.Errorf("%s 的类型 = %q, 想要 rest / work / festival", e.Date, e.Type)
		}
	}

	// 本地预测元旦、端午、春节、清明的放假与调休；劳动节、国庆节、中秋只预测日期。
	wantRest := map[string]string{
		"2026-01-01": "元旦", "2026-01-02": "元旦", "2026-01-03": "元旦",
		"2026-02-15": "春节", "2026-02-16": "春节", "2026-02-17": "春节",
		"2026-02-18": "春节", "2026-02-19": "春节", "2026-02-20": "春节",
		"2026-02-21": "春节", "2026-02-22": "春节", "2026-02-23": "春节",
		"2026-04-04": "清明节", "2026-04-05": "清明节", "2026-04-06": "清明节",
		"2026-06-19": "端午节", "2026-06-20": "端午节", "2026-06-21": "端午节",

		"2027-01-01": "元旦", "2027-01-02": "元旦", "2027-01-03": "元旦",
		"2027-02-05": "春节", "2027-02-06": "春节", "2027-02-07": "春节",
		"2027-02-08": "春节", "2027-02-09": "春节", "2027-02-10": "春节",
		"2027-02-11": "春节", "2027-02-12": "春节", "2027-02-13": "春节",
		"2027-04-03": "清明节", "2027-04-04": "清明节", "2027-04-05": "清明节",
		"2027-06-09": "端午节",
	}
	wantWork := map[string]string{
		"2026-01-04": "元旦",
		"2026-02-14": "春节", "2026-02-28": "春节",
		"2027-01-31": "春节", "2027-02-14": "春节",
	}
	wantFestival := map[string]string{
		"2026-05-01": "劳动节", "2026-10-01": "国庆节", "2026-09-25": "中秋节",
		"2027-05-01": "劳动节", "2027-10-01": "国庆节", "2027-09-15": "中秋节",
	}

	if len(rest) != len(wantRest) {
		t.Errorf("放假日数 = %d, 想要 %d：%+v", len(rest), len(wantRest), rest)
	}
	for date, name := range wantRest {
		if rest[date] != name {
			t.Errorf("%s = %q, 想要 %q", date, rest[date], name)
		}
	}
	if len(work) != len(wantWork) {
		t.Errorf("调休上班日数 = %d, 想要 %d：%+v", len(work), len(wantWork), work)
	}
	for date, name := range wantWork {
		if work[date] != name {
			t.Errorf("%s 调休 = %q, 想要 %q", date, work[date], name)
		}
	}
	if len(festival) != len(wantFestival) {
		t.Errorf("节日数 = %d, 想要 %d：%+v", len(festival), len(wantFestival), festival)
	}
	for date, name := range wantFestival {
		if festival[date] != name {
			t.Errorf("%s 节日 = %q, 想要 %q", date, festival[date], name)
		}
	}
}
