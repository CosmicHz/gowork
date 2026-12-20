package holiday

import (
	"io"
	"net/http"
	"testing"
	"time"
)

func TestSolarTermTableShape(t *testing.T) {
	if got := len(solarTermDays); got != 201 {
		t.Fatalf("表的年数 = %d, 想要 201", got)
	}
	if got := len(solarTermNames); got != solarTermCount {
		t.Fatalf("节气名数 = %d, 想要 %d", got, solarTermCount)
	}
	for year := solarTermBaseYear; year < solarTermBaseYear+201; year++ {
		if len(solarTermDays[year-solarTermBaseYear]) != solarTermCount {
			t.Errorf("%d 年的节气数 = %d, 想要 %d", year, len(solarTermDays[year-solarTermBaseYear]), solarTermCount)
		}
	}
}

// TestSolarTermDates 用若干已知年份的节气日期校验查表结果（日级精度）。
func TestSolarTermDates(t *testing.T) {
	cases := []struct {
		term string
		year int
		want string
	}{
		{"立春", 2026, "2026-02-04"},
		{"清明", 2026, "2026-04-05"},
		{"清明", 2024, "2024-04-04"},
		{"清明", 2025, "2025-04-04"},
		{"清明", 2027, "2027-04-05"},
		{"冬至", 2026, "2026-12-22"},
		{"冬至", 2025, "2025-12-21"},
		{"小寒", 1900, "1900-01-06"},
		{"冬至", 2100, "2100-12-22"},
	}

	nameIndex := make(map[string]int, len(solarTermNames))
	for i, n := range solarTermNames {
		nameIndex[n] = i
	}
	for _, c := range cases {
		idx, ok := nameIndex[c.term]
		if !ok {
			t.Fatalf("未知节气名 %q", c.term)
		}
		got, ok := solarTermDate(c.year, idx)
		if !ok {
			t.Errorf("solarTermDate(%d, %s) 不可用", c.year, c.term)
			continue
		}
		if s := got.Format(time.DateOnly); s != c.want {
			t.Errorf("%d %s = %s, 想要 %s", c.year, c.term, s, c.want)
		}
	}
}

func TestSolarTermOutOfRange(t *testing.T) {
	if _, ok := solarTermDate(1899, 0); ok {
		t.Error("1899 年应在表范围外")
	}
	if _, ok := solarTermDate(2101, 0); ok {
		t.Error("2101 年应在表范围外")
	}
	if _, ok := solarTermDate(2026, -1); ok {
		t.Error("负下标应返回 false")
	}
	if _, ok := solarTermDate(2026, solarTermCount); ok {
		t.Error("越界下标应返回 false")
	}
}

// TestSolarTermsInYear 校验整年 24 个节气：数量、递增、全部落在所属月份。
func TestSolarTermsInYear(t *testing.T) {
	terms, ok := solarTermsInYear(2026)
	if !ok {
		t.Fatal("2026 年应当可用")
	}
	if len(terms) != solarTermCount {
		t.Fatalf("节气数 = %d, 想要 %d", len(terms), solarTermCount)
	}
	for i, term := range terms {
		if term.Name != solarTermNames[i] {
			t.Errorf("第 %d 个节气 = %q, 想要 %q", i, term.Name, solarTermNames[i])
		}
		if want := time.Month(i/2 + 1); term.Date.Month() != want {
			t.Errorf("%s 月份 = %d, 想要 %d", term.Name, term.Date.Month(), want)
		}
		if i > 0 && !term.Date.After(terms[i-1].Date) {
			t.Errorf("%s (%s) 应晚于前一个节气 %s", term.Name, term.Date.Format(time.DateOnly), terms[i-1].Date.Format(time.DateOnly))
		}
	}

	if _, ok := solarTermsInYear(1899); ok {
		t.Error("1899 年应在表范围外")
	}
}

func TestQingmingDate(t *testing.T) {
	got, ok := qingmingDate(2026)
	if !ok {
		t.Fatal("2026 清明应当可用")
	}
	if s := got.Format(time.DateOnly); s != "2026-04-05" {
		t.Errorf("2026 清明 = %s, 想要 2026-04-05", s)
	}
	if _, ok := qingmingDate(2101); ok {
		t.Error("2101 年应在表范围外")
	}
}

// TestQingmingEnterDays 钉住「清明落进预测」：断网时清明应作为放假日出现，
// 并按单日拼接规则给出放假天数。
func TestQingmingEnterDays(t *testing.T) {
	isolateCache(t)
	now := time.Date(2026, 3, 30, 10, 0, 0, 0, time.Local)
	stubTransport(t, func(*http.Request) (*http.Response, error) {
		return nil, io.EOF
	})

	// 3 月 30 日：最近的放假日应是 4 月 4 日起的清明（元旦、春节、端午都已过去）。
	s := Summary(now)
	if !s.Vacation.Known || s.Vacation.Name != "清明节" {
		t.Errorf("Vacation = %+v, 想要 清明节", s.Vacation)
	}
	if s.Vacation.Known {
		if got := s.Vacation.Date.Format(time.DateOnly); got != "2026-04-04" {
			t.Errorf("清明放假首日 = %s, 想要 2026-04-04", got)
		}
		if s.Vacation.Days != 3 {
			t.Errorf("清明放假天数 = %d, 想要 3", s.Vacation.Days)
		}
	}
}
