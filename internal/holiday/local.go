package holiday

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"gowork/internal/config"
)

// 两个本地文件都放在用户配置目录（与 config.toml 同目录）。
// 可信文件始终并入节假日缓存记录，只补网络数据缺口；后备文件只在两个网络来源都失败时使用。
const (
	trustedHolidayFile  = "holidays.toml"
	fallbackHolidayFile = "holidays-fallback.toml"
	maxLocalHolidayDays = 60
)

type localHolidayFile struct {
	Holidays []localHolidayEntry `toml:"holiday"`
}

type localHolidayEntry struct {
	Date string `toml:"date"`
	Name string `toml:"name"`
	Type string `toml:"type"`
	Days int    `toml:"days"`
}

// trustedHolidayEvents 读取可信本地文件；文件缺失或格式错误时返回空。
func trustedHolidayEvents() []cachedHolidayEvent {
	return readLocalHolidays(trustedHolidayFile)
}

// fallbackHolidayEvents 读取后备本地文件；文件缺失或格式错误时返回空。
func fallbackHolidayEvents() []cachedHolidayEvent {
	return readLocalHolidays(fallbackHolidayFile)
}

func readLocalHolidays(name string) []cachedHolidayEvent {
	dir, err := config.ConfigDir()
	if err != nil {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil
	}

	var f localHolidayFile
	if err := toml.Unmarshal(raw, &f); err != nil {
		return nil
	}
	var events []cachedHolidayEvent
	for _, h := range f.Holidays {
		events = append(events, expandLocalHoliday(h)...)
	}
	return normalizeEvents(events)
}

// expandLocalHoliday 把一个文件条目展开成逐日事件；非法条目返回空。
func expandLocalHoliday(h localHolidayEntry) []cachedHolidayEvent {
	name := strings.TrimSpace(h.Name)
	if name == "" {
		return nil
	}
	start, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(h.Date), time.Local)
	if err != nil {
		return nil
	}

	switch strings.ToLower(strings.TrimSpace(h.Type)) {
	case "festival":
		return []cachedHolidayEvent{{Date: start.Format(time.DateOnly), Name: name, Type: "festival"}}
	case "rest":
		days := h.Days
		if days == 0 {
			days = 1
		}
		if days < 1 || days > maxLocalHolidayDays {
			return nil
		}
		events := make([]cachedHolidayEvent, 0, days)
		for i := 0; i < days; i++ {
			events = append(events, cachedHolidayEvent{
				Date: start.AddDate(0, 0, i).Format(time.DateOnly),
				Name: name,
				Type: "rest",
			})
		}
		return events
	}
	return nil
}

// predictionMatchWindow 用来判断两条记录是否属于同一次节日。
// 同一次节日内的日期相差不会超过一个月，跨年的同一节日则相差约一年。
const predictionMatchWindow = 40 * 24 * time.Hour

var (
	coverRest     = map[string]bool{"rest": true}
	coverAnyEvent = map[string]bool{"rest": true, "festival": true, "work": true}
)

// namesOverlap 判断两个节日名是否指同一节日；上游可能把两个节日合称，
// 如「国庆节、中秋节」。
func namesOverlap(a, b string) bool {
	return a != "" && b != "" && (strings.Contains(a, b) || strings.Contains(b, a))
}

// coveredBy 判断 events 里是否有与 target 同名、日期相近且类型在 types 里的记录。
func coveredBy(events []cachedHolidayEvent, target cachedHolidayEvent, types map[string]bool) bool {
	targetDate, err := time.ParseInLocation(time.DateOnly, target.Date, time.Local)
	if err != nil {
		return false
	}
	for _, e := range events {
		if !types[e.Type] || !namesOverlap(e.Name, target.Name) {
			continue
		}
		d, err := time.ParseInLocation(time.DateOnly, e.Date, time.Local)
		if err != nil {
			continue
		}
		if diff := targetDate.Sub(d); diff >= -predictionMatchWindow && diff <= predictionMatchWindow {
			return true
		}
	}
	return false
}

// needsPrediction 判断展示合并是否还需要本地预测：官方事件与可信文件都没有
// 覆盖当前年与下一年会预测的节日时才算需要。判定与 mergeForDisplay 一致：
// 官方有 rest、或可信文件有任意记录，都视为已覆盖。
// 覆盖的节日与 predictedEvents 一致：元旦、劳动节、国庆节、清明、春节、端午、中秋。
func needsPrediction(official, trusted []cachedHolidayEvent, now time.Time) bool {
	for year := now.Year(); year <= now.Year()+1; year++ {
		days := []cachedHolidayEvent{
			predictionTarget("元旦", time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local)),
			predictionTarget("劳动节", time.Date(year, time.May, 1, 0, 0, 0, 0, time.Local)),
			predictionTarget("国庆节", time.Date(year, time.October, 1, 0, 0, 0, 0, time.Local)),
		}
		if qm, ok := qingmingDate(year); ok {
			days = append(days, predictionTarget("清明节", qm))
		}
		if cny, ok := chineseNewYear(year); ok {
			days = append(days, predictionTarget("春节", cny))
			if duanwu, ok := lunarFifthMonthFifth(year, cny); ok {
				days = append(days, predictionTarget("端午节", duanwu))
			}
			if midAutumn, ok := lunarMonthDay(year, 8, 15, cny); ok {
				days = append(days, predictionTarget("中秋节", midAutumn))
			}
		}
		for _, target := range days {
			if !coveredBy(official, target, coverRest) && !coveredBy(trusted, target, coverAnyEvent) {
				return true
			}
		}
	}
	return false
}

// predictionTarget 构造一条用于覆盖判定的预测事件；只有名称与日期参与判定。
func predictionTarget(name string, day time.Time) cachedHolidayEvent {
	return cachedHolidayEvent{Name: name, Date: day.Format(time.DateOnly), Type: "rest"}
}

// mergeForDisplay 把上游数据、可信缓存与本地预测合成展示用列表。
// 可信缓存只补缺口：上游已有某节日的假期信息时采用上游信息；
// 上游未记录时用可信缓存补假期信息；
// 预测在上游已有 rest 或可信数据已有任何记录时跳过，避免覆盖更可靠的来源。
func mergeForDisplay(official, trusted, predicted []cachedHolidayEvent) []cachedHolidayEvent {
	merged := make([]cachedHolidayEvent, 0, len(official)+len(trusted)+len(predicted))
	merged = append(merged, official...)

	for _, t := range trusted {
		types := coverAnyEvent
		if t.Type == "rest" {
			types = coverRest
		}
		if coveredBy(official, t, types) {
			continue
		}
		merged = append(merged, t)
	}

	for _, p := range predicted {
		if coveredBy(official, p, coverRest) || coveredBy(trusted, p, coverAnyEvent) {
			continue
		}
		merged = append(merged, p)
	}
	return normalizeEvents(merged)
}

// mergeFallback 用后备文件补充内置规则：文件已覆盖的同次节日不再使用内置数据。
func mergeFallback(file, builtin []cachedHolidayEvent) []cachedHolidayEvent {
	merged := make([]cachedHolidayEvent, 0, len(file)+len(builtin))
	merged = append(merged, file...)
	for _, b := range builtin {
		if coveredBy(file, b, coverAnyEvent) {
			continue
		}
		merged = append(merged, b)
	}
	return normalizeEvents(merged)
}
