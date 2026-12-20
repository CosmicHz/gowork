package holiday

import "time"

// 二十四节气查表。数据见 solarterm_table.go。
// 表里只存「东八区的公历日」，因为节气落在哪个公历月是固定的：
// 下标 i 的（第 i+1 个）节气恒在 i/2+1 月。同时也不需要精确时刻。
const (
	// solarTermCount 是每年的节气数。
	solarTermCount = 24
	// solarTermBaseYear 是表的起始年份。
	solarTermBaseYear = 1900
	// qingmingTermIndex 是「清明」在二十四节气里的下标（4 月，排第 7 个）。
	// 「清明」既是节气也是传统节日，是本地预测里唯一用到节气的节日。
	qingmingTermIndex = 6
)

// solarTerm 是一个节气名称与它的公历日期。
type solarTerm struct {
	Name string
	Date time.Time
}

// solarTermDate 返回某年某个节气的公历日期；年份超出表范围时 ok=false。
// index 是二十四节气顺序里的下标（见 solarTermNames）。
// 表按 [年-1900][节气下标] 组织，这里只需一次减法定位年份，日直接取值、月由下标推出。
// 表里存的是北京时间下的公历日，直接按「该年该月第几天」构造，不做任何时区换算，
// 所以结果与运行机器的时区无关（否则 2026 立春在 UTC 会被算成 2 月 3 日）。
func solarTermDate(year, index int) (time.Time, bool) {
	offset := year - solarTermBaseYear
	if offset < 0 || offset >= len(solarTermDays) || index < 0 || index >= solarTermCount {
		return time.Time{}, false
	}
	day := solarTermDays[offset][index]
	return time.Date(year, time.Month(index/2+1), int(day), 0, 0, 0, 0, time.Local), true
}

// solarTermsInYear 返回某年的二十四个节气，顺序与 solarTermNames 一致。
func solarTermsInYear(year int) ([]solarTerm, bool) {
	offset := year - solarTermBaseYear
	if offset < 0 || offset >= len(solarTermDays) {
		return nil, false
	}
	terms := make([]solarTerm, 0, solarTermCount)
	for i := range solarTermCount {
		date, _ := solarTermDate(year, i)
		terms = append(terms, solarTerm{Name: solarTermNames[i], Date: date})
	}
	return terms, true
}

// qingmingDate 返回某年清明节（节气）的公历日期；超出表范围时 ok=false。
func qingmingDate(year int) (time.Time, bool) {
	return solarTermDate(year, qingmingTermIndex)
}
