package holiday

import (
	"testing"
	"time"
)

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
		2028: "2028-10-03", // 闰五月导致中秋偏晚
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
