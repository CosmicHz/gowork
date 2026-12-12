// Package holiday 负责节假日查询、磁盘缓存与仪表盘文案。
package holiday

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gowork/internal/config"
)

const holidayAPI = "https://uapis.cn/api/v1/misc/holiday-calendar"

// holidayCNURL 是后备数据源：NateScarlet/holiday-cn 按年提供中国法定节假日。
// 它的年份按国务院文件标题计算，12 月的日期可能落在下一年的文件里，所以总要查两个年份。
const holidayCNURL = "https://fastly.jsdelivr.net/gh/NateScarlet/holiday-cn@master/%d.json"

// 缓存来源与新鲜度。主接口正常时沿用旧行为：只要还有未来事件就一直复用；
// 后备来源只在较短窗口内复用，过期后重新尝试主接口。
const (
	sourcePrimary   = "primary"
	sourceHolidayCN = "holiday-cn"
	sourceLocal     = "local"

	holidayCNCacheTTL = 24 * time.Hour
	localCacheTTL     = time.Hour
)

// workFetchBudget 是普通运行（work）愿意为节假日网络等待的总上限。
// 超时后先复用过期缓存，没有可用缓存才走本地规则；完整抓取交给 prepare。
const workFetchBudget = 1000 * time.Millisecond

// cacheVersion 变更数据源或缓存结构时递增；版本不匹配的缓存直接丢弃。
const cacheVersion = 5

// Holiday 是一次查询的结果；Known 为 false 时表示数据不可用。
type Holiday struct {
	Known bool
	Date  time.Time
	Name  string
	Days  int
	Icon  string
}

type holidayResponse struct {
	Days   []holidayDay  `json:"days"`
	Nearby holidayNearby `json:"nearby"`
}

type holidayNearby struct {
	Previous []holidayGroup `json:"previous"`
	Next     []holidayGroup `json:"next"`
}

type holidayDay struct {
	Date             string `json:"date"`
	LegalHolidayName string `json:"legal_holiday_name"`
	LegalHolidayType string `json:"legal_holiday_type"`
	SolarFestival    string `json:"solar_festival"`
	LunarFestival    string `json:"lunar_festival"`
}

type holidayGroup struct {
	Date   string         `json:"date"`
	Events []holidayEvent `json:"events"`
}

type holidayEvent struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type holidayCNEvent struct {
	Name     string `json:"name"`
	Date     string `json:"date"`
	IsOffDay bool   `json:"isOffDay"`
}

// holidayCNDocument 是 holiday-cn 的节假日文件结构；只有 days 有用。
type holidayCNDocument struct {
	Days []holidayCNEvent `json:"days"`
}

// 整理过的节日记录。
// 每条记录是「日期 + 名称 + 类型」，后续运行据此重新挑选最近的节日。
type holidayCache struct {
	Version   int                  `json:"version"`
	Source    string               `json:"source"`     // primary / holiday-cn / local
	FetchedAt time.Time            `json:"fetched_at"` // 该来源写入缓存的时间
	Events    []cachedHolidayEvent `json:"events"`
}

type cachedHolidayEvent struct {
	Date string `json:"date"`
	Name string `json:"name"`
	Type string `json:"type"` // rest（放假）、work（调休上班）或 festival（公历/农历节日）
}

// Failed 是数据不可用时的占位结果。
func Failed() Holiday {
	return Holiday{Name: "数据获取失败", Icon: "⚠️", Known: false}
}

// Next 返回下一个放假日或节日（保持“放假日优先”的旧行为）。
func Next(now time.Time) Holiday {
	events, ok := loadEvents(now)
	if !ok {
		return Failed()
	}
	h, err := selectFromEvents(events, now)
	if err != nil {
		return Failed()
	}
	return h
}

// Overview 是仪表盘「节日 / 假期」两行所需的数据。
type Overview struct {
	Festival Holiday // 最近的不放假节日；没有时 Known=false
	Vacation Holiday // 下一个放假日；没有时 Known=false
	Failed   bool    // 所有来源都不可用
}

// Summary 返回最近的不放假节日与下一个放假日，供仪表盘分两行展示。
func Summary(now time.Time) Overview {
	events, ok := loadEvents(now)
	if !ok {
		return Overview{Failed: true}
	}
	rest, festivals := eventMaps(events)
	today := startOfDay(now)

	var o Overview
	if start, name := earliestFrom(festivals, today); name != "" {
		o.Festival = Holiday{Known: true, Date: start, Name: name, Icon: holidayIcon(name)}
	}
	if start, name := earliestFrom(rest, today); name != "" {
		o.Vacation = Holiday{
			Known: true,
			Date:  start,
			Name:  name,
			Days:  restRun(rest, start),
			Icon:  holidayIcon(name),
		}
	}
	return o
}

// loadEvents 按来源链取出展示用事件列表，并完成可信文件与本地预测的合并。
// 缓存只写官方网络事件；本地来源写 sourceLocal 短缓存。
func loadEvents(now time.Time) ([]cachedHolidayEvent, bool) {
	trusted := trustedHolidayEvents()
	predicted := predictedEvents(now)

	if events, ok := freshCachedEvents(now); ok {
		return mergeForDisplay(events, trusted, predicted), true
	}

	ctx, cancel := context.WithTimeout(context.Background(), workFetchBudget)
	events, source, err := fetchNetwork(ctx, now)
	cancel()
	if err == nil {
		_ = writeCache(source, events, now)
		return mergeForDisplay(events, trusted, predicted), true
	}
	if events, ok := staleCachedEvents(now); ok {
		return mergeForDisplay(events, trusted, predicted), true
	}

	events = localEvents(now)
	events = mergeFallback(fallbackHolidayEvents(), events)
	// 网络完全不可用时，可信文件同样参与；它优先于后备文件与内置规则。
	events = mergeFallback(trusted, events)
	if _, err := selectFromEvents(events, now); err != nil {
		return nil, false
	}
	_ = writeCache(sourceLocal, events, now)
	return events, true
}

// Prepare 预热节假日缓存，供 `gowork prepare` 子命令使用。
// 缓存来源不是 local、未过该来源的新鲜期、且最晚事件距今超过 prepareMargin 时直接复用；
// 否则按主接口 → holiday-cn 的顺序完整抓取（work 命令的自动抓取是 1000ms 超时，这里要更长）并写盘。
// 返回的 Holiday 已合并可信文件与本地预测；refreshed 表示这次是否真的重新抓取；
// error 表示抓取或写盘失败。
func Prepare(now time.Time) (Holiday, bool, error) {
	if h, ok := usableCache(now); ok {
		return h, false, nil
	}

	events, source, err := fetchNetwork(context.Background(), now)
	if err != nil {
		return Holiday{}, false, err
	}
	h, err := selectFromEvents(mergeForDisplay(events, trustedHolidayEvents(), predictedEvents(now)), now)
	if err != nil {
		return Holiday{}, false, err
	}
	if err := writeCache(source, events, now); err != nil {
		return Holiday{}, false, err
	}
	return h, true, nil
}

// usableCache 判断缓存能否直接供 Prepare 复用：
// 来源不是 local、未过该来源的新鲜期、最晚事件距今超过 prepareMargin，
// 且还能挑出未来节日。满足时返回合并可信文件与本地预测后的展示结果和 true。
// 本地规则只是显示兜底，数据不可靠，不当作可复用缓存。
func usableCache(now time.Time) (Holiday, bool) {
	c, err := loadCache()
	if err != nil || c.Source == sourceLocal || !freshCache(c, now) {
		return Holiday{}, false
	}
	if lastEventDate(c.Events).Sub(startOfDay(now)) <= prepareMargin {
		return Holiday{}, false
	}
	h, err := selectFromEvents(mergeForDisplay(c.Events, trustedHolidayEvents(), predictedEvents(now)), now)
	if err != nil {
		return Holiday{}, false
	}
	return h, true
}

// prepareMargin 是缓存剩余覆盖期的下限：最晚的事件日期距今不足这么多天时提前刷新，
// 避免缓存刚好在下一次运行时过期。
const prepareMargin = 7 * 24 * time.Hour

// lastEventDate 返回缓存里最晚的事件日期；没有可解析的日期时返回零值。
func lastEventDate(events []cachedHolidayEvent) time.Time {
	var last time.Time
	for _, e := range events {
		d, err := time.ParseInLocation(time.DateOnly, e.Date, time.Local)
		if err != nil {
			continue
		}
		if d.After(last) {
			last = d
		}
	}
	return last
}

// Line 把查询结果渲染成仪表盘「节日」行的一句话。
func Line(h Holiday, now time.Time) string {
	if !h.Known {
		return h.Name + h.Icon
	}

	days := int(h.Date.Sub(startOfDay(now)) / (24 * time.Hour))
	var msg string
	switch {
	case days == 0:
		msg = "就是今天！快乐！"
	case days == 1:
		msg = "就在明天！"
	case days <= 3:
		msg = fmt.Sprintf("还有 %d 天，倒计时开始！", days)
	default:
		msg = fmt.Sprintf("还有 %d 天", days)
	}
	if h.Days > 0 {
		msg += fmt.Sprintf("  (放假 %d 天)", h.Days)
	}
	return h.Name + h.Icon + "  " + msg
}

// fetchNetwork 依次尝试联网来源，返回第一个能挑出未来节日的来源。
// primary 失败或数据不可用就换 holiday-cn，两个都失败才返回错误。
func fetchNetwork(ctx context.Context, now time.Time) ([]cachedHolidayEvent, string, error) {
	var lastErr error
	for _, src := range []struct {
		name string
		load func(context.Context, time.Time) ([]cachedHolidayEvent, error)
	}{
		{sourcePrimary, primaryEvents},
		{sourceHolidayCN, holidayCNEvents},
	} {
		events, err := src.load(ctx, now)
		if err != nil {
			lastErr = err
			continue
		}
		if _, err := selectFromEvents(events, now); err != nil {
			lastErr = err
			continue
		}
		return events, src.name, nil
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的节日数据")
	}
	return nil, "", lastErr
}

// primaryEvents 请求主接口并整理成事件列表。
func primaryEvents(ctx context.Context, now time.Time) ([]cachedHolidayEvent, error) {
	resp, err := fetchPrimary(ctx, now)
	if err != nil {
		return nil, err
	}
	return collectEvents(resp), nil
}

// fetchPrimary 按天查询今天的万年历和节日，一次请求拿回当天与前后两段节日。
// 取到的节日包含公历、农历节日和节气。
// API 接受一个 exclude_past 参数，文档写的是“过滤今天之前已经过去的节日”，
// 但是我们不传，因为它所谓的“今天”是服务器时间，不是我们传的 date，传的话可能导致困惑，
// 特此记录。
func fetchPrimary(ctx context.Context, now time.Time) (holidayResponse, error) {
	q := url.Values{}
	q.Set("date", now.Format(time.DateOnly))
	q.Set("holiday_type", "all")
	q.Set("include_nearby", "true")
	q.Set("nearby_limit", "30")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, holidayAPI+"?"+q.Encode(), nil)
	if err != nil {
		return holidayResponse{}, err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return holidayResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return holidayResponse{}, fmt.Errorf("接口返回 %s", resp.Status)
	}

	var r holidayResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return holidayResponse{}, err
	}
	return r, nil
}

// holidayCNEvents 抓取 holiday-cn 的当前年与下一年文件并合并。
// 只保留 isOffDay 为 true 的放假日，调休上班日（false）忽略。
// 两个年份只要有一个成功就算成功：次年的文件在排期公布前通常并不存在。
func holidayCNEvents(ctx context.Context, now time.Time) ([]cachedHolidayEvent, error) {
	years := []int{now.Year(), now.Year() + 1}
	client := &http.Client{Timeout: 3 * time.Second}

	type result struct {
		events []cachedHolidayEvent
		err    error
	}
	results := make(chan result, len(years))
	for _, year := range years {
		go func(year int) {
			events, err := fetchHolidayCNYear(ctx, client, year)
			results <- result{events, err}
		}(year)
	}

	var (
		events  []cachedHolidayEvent
		lastErr error
		ok      int
	)
	for range years {
		r := <-results
		if r.err != nil {
			lastErr = r.err
			continue
		}
		ok++
		events = append(events, r.events...)
	}
	if ok == 0 {
		return nil, lastErr
	}
	return normalizeEvents(events), nil
}

// fetchHolidayCNYear 读取 holiday-cn 的一个年份文件。
func fetchHolidayCNYear(ctx context.Context, client *http.Client, year int) ([]cachedHolidayEvent, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(holidayCNURL, year), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("holiday-cn 返回 %s", resp.Status)
	}

	var doc holidayCNDocument
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	var events []cachedHolidayEvent
	for _, d := range doc.Days {
		if !d.IsOffDay || d.Date == "" || d.Name == "" {
			continue
		}
		events = append(events, cachedHolidayEvent{Date: d.Date, Name: d.Name, Type: "rest"})
	}
	return events, nil
}

// normalizeEvents 按日期与类型去重并排序，供多来源合并后使用。
func normalizeEvents(events []cachedHolidayEvent) []cachedHolidayEvent {
	seen := make(map[string]bool, len(events))
	out := make([]cachedHolidayEvent, 0, len(events))
	for _, e := range events {
		key := e.Date + "/" + e.Type
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Type < out[j].Type
	})
	return out
}

// fixedHolidayRule 是本地后备里不预测调休的固定日期规则。
// 只给法定放假日，不含周末与调休拼出的连休；元旦与春节由预测规则生成。
// days 是法定放假天数。
type fixedHolidayRule struct {
	name  string
	month time.Month
	day   int
	days  int
}

var fixedHolidayRules = []fixedHolidayRule{
	{"劳动节", time.May, 1, 2},
	{"国庆节", time.October, 1, 3},
}

// localEvents 用本地规则生成当前年与下一年的放假日与调休上班日：
// 元旦、端午、春节按星期预测，劳动节与国庆节只给固定法定日期。
func localEvents(now time.Time) []cachedHolidayEvent {
	events := predictedEvents(now)
	for year := now.Year(); year <= now.Year()+1; year++ {
		for _, rule := range fixedHolidayRules {
			for i := 0; i < rule.days; i++ {
				d := time.Date(year, rule.month, rule.day+i, 0, 0, 0, 0, time.Local)
				events = append(events, cachedHolidayEvent{
					Date: d.Format(time.DateOnly),
					Name: rule.name,
					Type: "rest",
				})
			}
		}
	}
	return normalizeEvents(events)
}

// parseHoliday 从按天查询的结果里挑出今天或之后的节日。
// 优先取法定节假日（legal_rest）并统计整段放假天数；法定排期还没公布时，
// 退回最近的一个公历/农历节日，只是没有放假天数可报。节气不算节日。
func parseHoliday(r holidayResponse, now time.Time) (Holiday, error) {
	return selectFromEvents(collectEvents(r), now)
}

// selectFromEvents 从整理后的事件列表里挑出今天或之后最近的节日。
func selectFromEvents(events []cachedHolidayEvent, now time.Time) (Holiday, error) {
	rest, festivals := eventMaps(events)
	return selectHoliday(rest, festivals, now)
}

// collectEvents 把取到的“节日列表”与“前后最近节日”（放假天数要向前补齐）整理成去重后的记录列表。
func collectEvents(r holidayResponse) []cachedHolidayEvent {
	seen := make(map[string]bool)
	var events []cachedHolidayEvent
	add := func(date, name, typ string) {
		if date == "" || name == "" || seen[date+"/"+typ] {
			return
		}
		seen[date+"/"+typ] = true
		events = append(events, cachedHolidayEvent{Date: date, Name: name, Type: typ})
	}

	if len(r.Days) > 0 {
		d := r.Days[0]
		if d.LegalHolidayType == "rest" {
			add(d.Date, d.LegalHolidayName, "rest")
		}
		if name := firstNames(d.SolarFestival, d.LunarFestival); name != "" {
			add(d.Date, name, "festival")
		}
	}
	for _, groups := range [][]holidayGroup{r.Nearby.Previous, r.Nearby.Next} {
		for _, g := range groups {
			for _, e := range g.Events {
				switch e.Type {
				case "legal_rest":
					add(g.Date, e.Name, "rest")
				case "solar_festival", "lunar_festival":
					add(g.Date, e.Name, "festival")
				}
			}
		}
	}

	sort.Slice(events, func(i, j int) bool {
		if events[i].Date != events[j].Date {
			return events[i].Date < events[j].Date
		}
		return events[i].Type < events[j].Type
	})
	return events
}

// eventMaps 把记录列表拆成「日期 -> 名称」的两张表。
func eventMaps(events []cachedHolidayEvent) (rest, festivals map[string]string) {
	rest = make(map[string]string)
	festivals = make(map[string]string)
	for _, e := range events {
		switch e.Type {
		case "rest":
			rest[e.Date] = e.Name
		case "festival":
			festivals[e.Date] = e.Name
		}
	}
	return rest, festivals
}

// selectHoliday 在两张日期表里挑出今天或之后最近的一个，并算出放假天数。
func selectHoliday(rest, festivals map[string]string, now time.Time) (Holiday, error) {
	today := startOfDay(now)

	if start, name := earliestFrom(rest, today); name != "" {
		return Holiday{
			Known: true,
			Date:  start,
			Name:  name,
			Days:  restRun(rest, start),
			Icon:  holidayIcon(name),
		}, nil
	}
	if start, name := earliestFrom(festivals, today); name != "" {
		return Holiday{
			Known: true,
			Date:  start,
			Name:  name,
			Icon:  holidayIcon(name),
		}, nil
	}
	return Holiday{}, errors.New("接口没有可用的节日")
}

// firstNames 返回第一个非空名字。
func firstNames(names ...string) string {
	for _, name := range names {
		if name != "" {
			return name
		}
	}
	return ""
}

// earliestFrom 返回不早于 today 的最近日期及其名称。
func earliestFrom(dates map[string]string, today time.Time) (time.Time, string) {
	var start time.Time
	name := ""
	for date, n := range dates {
		d, err := time.ParseInLocation(time.DateOnly, date, time.Local)
		if err != nil || d.Before(today) {
			continue
		}
		if start.IsZero() || d.Before(start) {
			start, name = d, n
		}
	}
	return start, name
}

// restRun 返回 start 所在的那段连续放假一共多少天：先向前找到头，再往后数。
// 用整段长度而不是剩余天数，这样假期中途看到的也是「放假 N 天」。
func restRun(rest map[string]string, start time.Time) int {
	first := start
	for {
		prev := first.AddDate(0, 0, -1).Format(time.DateOnly)
		if _, ok := rest[prev]; !ok {
			break
		}
		first = first.AddDate(0, 0, -1)
	}

	n := 0
	for d := first; ; d = d.AddDate(0, 0, 1) {
		if _, ok := rest[d.Format(time.DateOnly)]; !ok {
			return n
		}
		n++
	}
}

// freshCachedEvents 返回仍在新鲜期内、且还能挑出未来节日的缓存事件。
// 缓存里的原始事件不含可信文件与本地预测；展示时由 loadEvents 合并。
func freshCachedEvents(now time.Time) ([]cachedHolidayEvent, bool) {
	c, err := loadCache()
	if err != nil || !freshCache(c, now) {
		return nil, false
	}
	if _, err := selectFromEvents(c.Events, now); err != nil {
		return nil, false
	}
	return c.Events, true
}

// cachedHoliday 从缓存里挑出今天或之后最近的节日；缓存已过该来源的新鲜期或
// 离此时不足 margin 时视为不可用（margin <= 0 表示不要求剩余期）。
func cachedHoliday(now time.Time, margin time.Duration) (Holiday, bool) {
	c, err := loadCache()
	if err != nil || !freshCache(c, now) {
		return Holiday{}, false
	}
	return holidayFromCache(c, now, margin)
}

// holidayFromCache 从缓存事件里挑节日，并按 margin 检查覆盖期。
func holidayFromCache(c holidayCache, now time.Time, margin time.Duration) (Holiday, bool) {
	h, err := selectFromEvents(c.Events, now)
	if err != nil {
		return Holiday{}, false
	}
	if margin > 0 && lastEventDate(c.Events).Sub(startOfDay(now)) <= margin {
		return Holiday{}, false
	}
	return h, true
}

// freshCache 判断缓存是否还在该来源的复用窗口内。
// 主接口的缓存沿用旧行为：只要还有未来事件就一直用。
func freshCache(c holidayCache, now time.Time) bool {
	switch c.Source {
	case sourceHolidayCN:
		return now.Sub(c.FetchedAt) < holidayCNCacheTTL
	case sourceLocal:
		return now.Sub(c.FetchedAt) < localCacheTTL
	}
	return true
}

// staleCachedEvents 在联网全部失败后复用过期缓存：数据虽然旧，但仍比本地规则准确。
// 顺手刷新时间戳，避免每次启动都重新等待超时；下次超过窗口再试网络。
func staleCachedEvents(now time.Time) ([]cachedHolidayEvent, bool) {
	c, err := loadCache()
	if err != nil {
		return nil, false
	}
	// 缓存里必须先有未过去的官方事件，否则预测不能替它续命。
	if _, err := selectFromEvents(c.Events, now); err != nil {
		return nil, false
	}
	c.FetchedAt = now
	_ = saveCache(c)
	return c.Events, true
}

// loadCache 读取并通过版本检查后的缓存。
// 错误保留给调用方判断（文件缺失、JSON 损坏、版本不符）。
func loadCache() (holidayCache, error) {
	path, err := cachePath()
	if err != nil {
		return holidayCache{}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return holidayCache{}, err
	}

	var c holidayCache
	if err := json.Unmarshal(raw, &c); err != nil {
		return holidayCache{}, err
	}
	if c.Version != cacheVersion {
		return holidayCache{}, fmt.Errorf("缓存版本 %d，期望 %d", c.Version, cacheVersion)
	}
	return c, nil
}

// writeCache 把事件列表连同来源与时间戳落盘。
func writeCache(source string, events []cachedHolidayEvent, now time.Time) error {
	return saveCache(holidayCache{
		Version:   cacheVersion,
		Source:    source,
		FetchedAt: now,
		Events:    events,
	})
}

// saveCache 直接写出缓存结构，供复用过期缓存时刷新时间戳。
func saveCache(c holidayCache) error {
	path, err := cachePath()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func cachePath() (string, error) {
	dir, err := config.CacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "holiday-cache.json"), nil
}

// startOfDay 返回传入时间戳对应日期的 0 点。
func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func holidayIcon(name string) string {
	switch {
	case strings.Contains(name, "元旦"):
		return "🎉"
	case strings.Contains(name, "春节"):
		return "🧧"
	case strings.Contains(name, "清明"):
		return "🌿"
	case strings.Contains(name, "劳动"):
		return "🔧"
	case strings.Contains(name, "端午"):
		return "🐉"
	case strings.Contains(name, "中秋"):
		return "🥮"
	case strings.Contains(name, "国庆"):
		return "🇨🇳"
	case strings.Contains(name, "情人"):
		return "💝"
	case strings.Contains(name, "妇女"):
		return "🌸"
	case strings.Contains(name, "愚人"):
		return "🤡"
	case strings.Contains(name, "儿童"):
		return "🍭"
	case strings.Contains(name, "圣诞"):
		return "🎄"
	case strings.Contains(name, "万圣"):
		return "🎃"
	default:
		return "📅"
	}
}
