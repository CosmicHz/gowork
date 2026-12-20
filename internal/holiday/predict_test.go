package holiday

import (
	"reflect"
	"testing"
	"time"
)

// dateList 把事件按类型拆成日期列表，方便断言。
func dateList(events []cachedHolidayEvent, typ string) []string {
	var dates []string
	for _, e := range events {
		if e.Type == typ {
			dates = append(dates, e.Date)
		}
	}
	return dates
}

// coveredFestivals 构造覆盖当前年与下一年所有预测节日的官方事件。
func coveredFestivals(now time.Time) []cachedHolidayEvent {
	var events []cachedHolidayEvent
	for year := now.Year(); year <= now.Year()+1; year++ {
		events = append(events, predictionTarget("元旦", time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local)))
		events = append(events, predictionTarget("劳动节", time.Date(year, time.May, 1, 0, 0, 0, 0, time.Local)))
		events = append(events, predictionTarget("国庆节", time.Date(year, time.October, 1, 0, 0, 0, 0, time.Local)))
		if qm, ok := qingmingDate(year); ok {
			events = append(events, predictionTarget("清明节", qm))
		}
		cny, ok := chineseNewYear(year)
		if !ok {
			continue
		}
		events = append(events, predictionTarget("春节", cny))
		if duanwu, ok := lunarFifthMonthFifth(year, cny); ok {
			events = append(events, predictionTarget("端午节", duanwu))
		}
		if midAutumn, ok := lunarMonthDay(year, 8, 15, cny); ok {
			events = append(events, predictionTarget("中秋节", midAutumn))
		}
	}
	return events
}

// TestNeedsPredictionMatchesMerge 钉住惰性判定与合并结果一致：
// needsPrediction 为 false 时，跳过预测与传入预测必须得到同一份事件列表。
func TestNeedsPredictionMatchesMerge(t *testing.T) {
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.Local)
	official := coveredFestivals(now)
	if needsPrediction(official, nil, now) {
		t.Fatal("官方数据已覆盖，不应要求预测")
	}
	got := mergeForDisplay(official, nil, nil)
	want := mergeForDisplay(official, nil, predictedEvents(now))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("跳过预测改变了合并结果：\n got %v\nwant %v", got, want)
	}
}

func BenchmarkPredictedEvents(b *testing.B) {
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.Local)
	b.ReportAllocs()
	for b.Loop() {
		_ = predictedEvents(now)
	}
}

// BenchmarkNeedsPredictionCovered 是顺利路径：官方数据已覆盖，本应跳过预测。
func BenchmarkNeedsPredictionCovered(b *testing.B) {
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.Local)
	official := coveredFestivals(now)
	b.ReportAllocs()
	for b.Loop() {
		if needsPrediction(official, nil, now) {
			b.Fatal("已覆盖时不应要求预测")
		}
	}
}

// BenchmarkNeedsPredictionGap 是最坏情况：没有官方数据，需要生成预测。
func BenchmarkNeedsPredictionGap(b *testing.B) {
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.Local)
	b.ReportAllocs()
	for b.Loop() {
		if !needsPrediction(nil, nil, now) {
			b.Fatal("没有官方数据时应要求预测")
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestChineseNewYear(t *testing.T) {
	cases := map[int]string{
		2025: "2025-01-29",
		2026: "2026-02-17",
		2027: "2027-02-06",
		2028: "2028-01-26",
		2029: "2029-02-13",
		2030: "2030-02-03",
		2031: "2031-01-23",
		2032: "2032-02-11",
		2033: "2033-01-31",
		2034: "2034-02-19",
		2035: "2035-02-08",
	}
	for year, want := range cases {
		got, ok := chineseNewYear(year)
		if !ok {
			t.Errorf("chineseNewYear(%d) 不可用", year)
			continue
		}
		if date := got.Format(time.DateOnly); date != want {
			t.Errorf("chineseNewYear(%d) = %s, 想要 %s", year, date, want)
		}
	}

	if _, ok := chineseNewYear(2101); ok {
		t.Error("超出年表范围时应返回 false")
	}
}

func TestDuanwuDate(t *testing.T) {
	cases := map[int]string{
		2025: "2025-05-31",
		2026: "2026-06-19",
		2027: "2027-06-09",
		2028: "2028-05-28", // 闰五月在端午之后
		2031: "2031-06-24", // 闰三月在端午之前
	}
	for year, want := range cases {
		cny, ok := chineseNewYear(year)
		if !ok {
			t.Fatalf("chineseNewYear(%d) 不可用", year)
		}
		got, ok := lunarFifthMonthFifth(year, cny)
		if !ok || got.Format(time.DateOnly) != want {
			t.Errorf("lunarFifthMonthFifth(%d) = %v, %v; 想要 %s", year, got, ok, want)
		}
	}
}

func TestMidAutumnDate(t *testing.T) {
	cases := map[int]string{
		2025: "2025-10-06",
		2026: "2026-09-25",
		2027: "2027-09-15",
		2028: "2028-10-03",
	}
	for year, want := range cases {
		cny, ok := chineseNewYear(year)
		if !ok {
			t.Fatalf("chineseNewYear(%d) 不可用", year)
		}
		got, ok := lunarMonthDay(year, 8, 15, cny)
		if !ok || got.Format(time.DateOnly) != want {
			t.Errorf("lunarMonthDay(%d, 8, 15) = %v, %v; 想要 %s", year, got, ok, want)
		}
	}
}

func TestNewYearArrangement(t *testing.T) {
	cases := []struct {
		year int
		rest []string
		work []string
	}{
		{
			year: 2025, // 周三
			rest: []string{"2025-01-01"},
		},
		{
			year: 2026, // 周四
			rest: []string{"2026-01-01", "2026-01-02", "2026-01-03"},
			work: []string{"2026-01-04"},
		},
		{
			year: 2027, // 周五
			rest: []string{"2027-01-01", "2027-01-02", "2027-01-03"},
		},
		{
			year: 2028, // 周六
			rest: []string{"2028-01-01", "2028-01-02", "2028-01-03"},
		},
		{
			year: 2029, // 周一
			rest: []string{"2028-12-30", "2028-12-31", "2029-01-01"},
		},
		{
			year: 2030, // 周二
			rest: []string{"2029-12-30", "2029-12-31", "2030-01-01"},
			work: []string{"2029-12-29"},
		},
		{
			year: 2034, // 周日
			rest: []string{"2033-12-31", "2034-01-01", "2034-01-02"},
		},
	}

	for _, c := range cases {
		events := newYearArrangement(c.year)
		if got := dateList(events, "rest"); !equalStrings(got, c.rest) {
			t.Errorf("%d 元旦放假 = %v, 想要 %v", c.year, got, c.rest)
		}
		if got := dateList(events, "work"); !equalStrings(got, c.work) {
			t.Errorf("%d 元旦调休 = %v, 想要 %v", c.year, got, c.work)
		}
	}
}

func TestMergePredictions(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	predicted := predictedEvents(now)

	// 官方已经给出 2026 年春节放假：只跳过这一年，2027 年的预测仍保留。
	official := []cachedHolidayEvent{{Date: "2026-02-17", Name: "春节", Type: "rest"}}
	merged := mergeForDisplay(official, nil, predicted)

	for _, e := range merged {
		if e.Name == "春节" && e.Date >= "2026-01-01" && e.Date < "2027-01-01" && e.Date != "2026-02-17" {
			t.Errorf("2026 年春节已有官方放假，不应再出现预测 %s", e.Date)
		}
	}
	has2027 := false
	for _, e := range merged {
		if e.Name == "春节" && e.Date == "2027-02-05" {
			has2027 = true
		}
	}
	if !has2027 {
		t.Error("2027 年春节没有官方数据，预测应当保留")
	}

	// 官方只给了节日、没有放假：预测应当补齐放假区间。
	official = []cachedHolidayEvent{{Date: "2026-02-17", Name: "春节", Type: "festival"}}
	merged = mergeForDisplay(official, nil, predicted)
	filled := false
	for _, e := range merged {
		if e.Name == "春节" && e.Date == "2026-02-15" && e.Type == "rest" {
			filled = true
		}
	}
	if !filled {
		t.Error("官方没有放假数据时，应当用预测补齐春节放假")
	}
}

func TestSpringFestivalArrangement(t *testing.T) {
	cases := []struct {
		cny  string
		rest []string
		work []string
	}{
		{
			cny: "2025-01-29", // 周三
			rest: []string{
				"2025-01-28", "2025-01-29", "2025-01-30", "2025-01-31",
				"2025-02-01", "2025-02-02", "2025-02-03", "2025-02-04",
			},
			work: []string{"2025-01-26", "2025-02-08"},
		},
		{
			cny: "2026-02-17", // 周二
			rest: []string{
				"2026-02-15", "2026-02-16", "2026-02-17", "2026-02-18", "2026-02-19",
				"2026-02-20", "2026-02-21", "2026-02-22", "2026-02-23",
			},
			work: []string{"2026-02-14", "2026-02-28"},
		},
		{
			cny: "2027-02-06", // 周六
			rest: []string{
				"2027-02-05", "2027-02-06", "2027-02-07", "2027-02-08", "2027-02-09",
				"2027-02-10", "2027-02-11", "2027-02-12", "2027-02-13",
			},
			work: []string{"2027-01-31", "2027-02-14"},
		},
		{
			cny: "2033-01-31", // 周一
			rest: []string{
				"2033-01-30", "2033-01-31", "2033-02-01", "2033-02-02", "2033-02-03",
				"2033-02-04", "2033-02-05", "2033-02-06", "2033-02-07",
			},
			work: []string{"2033-01-29", "2033-02-12"},
		},
		{
			cny: "2030-02-03", // 周日
			rest: []string{
				"2030-02-02", "2030-02-03", "2030-02-04", "2030-02-05",
				"2030-02-06", "2030-02-07", "2030-02-08", "2030-02-09",
			},
			work: []string{"2030-02-10"},
		},
		{
			cny: "2031-01-23", // 周四
			rest: []string{
				"2031-01-22", "2031-01-23", "2031-01-24", "2031-01-25",
				"2031-01-26", "2031-01-27", "2031-01-28", "2031-01-29",
			},
			work: []string{"2031-01-19", "2031-02-01"},
		},
		{
			cny: "2025-01-31", // 周五（仅用于覆盖分支）
			rest: []string{
				"2025-01-30", "2025-01-31", "2025-02-01", "2025-02-02",
				"2025-02-03", "2025-02-04", "2025-02-05", "2025-02-06",
			},
			work: []string{"2025-01-26", "2025-02-08"},
		},
	}

	for _, c := range cases {
		cny, err := time.ParseInLocation(time.DateOnly, c.cny, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		events := springFestivalArrangement(cny)
		if got := dateList(events, "rest"); !equalStrings(got, c.rest) {
			t.Errorf("%s 春节放假 = %v, 想要 %v", c.cny, got, c.rest)
		}
		if got := dateList(events, "work"); !equalStrings(got, c.work) {
			t.Errorf("%s 春节调休 = %v, 想要 %v", c.cny, got, c.work)
		}
	}
}
