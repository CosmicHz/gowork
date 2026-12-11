package holiday

import "time"

// lunarBaseYear 是农历年表的起始年份，也是 chineseNewYear 的计算基准：
// 2025 年春节为 2025-01-29（正月初一），之后逐年累加农历年长度。
const lunarBaseYear = 2025

// lunarYearInfo 是 2025–2100 年的农历年数据，每位含义：
//   - bit 15..4：正月到十二月，置位表示该月 30 天，否则 29 天；
//   - bit 16：闰月为 30 天（否则 29 天）；
//   - bit 3..0：闰月月份，0 表示无闰月。
//
// 只用来推算春节日期，不处理月、日。数据是通用的农历年表。
var lunarYearInfo = []uint32{
	0x0a6e6, // 2025
	0x0a4e0, // 2026
	0x0d260, // 2027
	0x0ea65, // 2028
	0x0d530, // 2029
	0x05aa0, // 2030
	0x076a3, // 2031
	0x096d0, // 2032
	0x04bd7, // 2033
	0x04ad0, // 2034
	0x0a4d0, // 2035
	0x1d0b6, // 2036
	0x0d250, // 2037
	0x0d520, // 2038
	0x0dd45, // 2039
	0x0b5a0, // 2040
	0x056d0, // 2041
	0x055b2, // 2042
	0x049b0, // 2043
	0x0a577, // 2044
	0x0a4b0, // 2045
	0x0aa50, // 2046
	0x1b255, // 2047
	0x06d20, // 2048
	0x0ada0, // 2049
	0x14b63, // 2050
	0x09370, // 2051
	0x049f8, // 2052
	0x04970, // 2053
	0x064b0, // 2054
	0x168a6, // 2055
	0x0ea50, // 2056
	0x06b20, // 2057
	0x1a6c4, // 2058
	0x0aae0, // 2059
	0x0a2e0, // 2060
	0x0d2e3, // 2061
	0x0c960, // 2062
	0x0d557, // 2063
	0x0d4a0, // 2064
	0x0da50, // 2065
	0x05d55, // 2066
	0x056a0, // 2067
	0x0a6d0, // 2068
	0x055d4, // 2069
	0x052d0, // 2070
	0x0a9b8, // 2071
	0x0a950, // 2072
	0x0b4a0, // 2073
	0x0b6a6, // 2074
	0x0ad50, // 2075
	0x055a0, // 2076
	0x0aba4, // 2077
	0x0a5b0, // 2078
	0x052b0, // 2079
	0x0b273, // 2080
	0x06930, // 2081
	0x07337, // 2082
	0x06aa0, // 2083
	0x0ad50, // 2084
	0x14b55, // 2085
	0x04b60, // 2086
	0x0a570, // 2087
	0x054e4, // 2088
	0x0d160, // 2089
	0x0e968, // 2090
	0x0d520, // 2091
	0x0daa0, // 2092
	0x16aa6, // 2093
	0x056d0, // 2094
	0x04ae0, // 2095
	0x0a9d4, // 2096
	0x0a2d0, // 2097
	0x0d150, // 2098
	0x0f252, // 2099
	0x0d520, // 2100
}

// lunarYearLength 返回一个农历年的天数；超出年表范围时返回 false。
func lunarYearLength(year int) (int, bool) {
	if year < lunarBaseYear || year >= lunarBaseYear+len(lunarYearInfo) {
		return 0, false
	}
	info := lunarYearInfo[year-lunarBaseYear]

	// 12 个月都按 29 天计，再按置位补成 30 天。
	days := 348
	for i := uint32(0x8000); i > 0x8; i >>= 1 {
		if info&i != 0 {
			days++
		}
	}
	if leap := int(info & 0xf); leap != 0 {
		if info&0x10000 != 0 {
			days += 30
		} else {
			days += 29
		}
	}
	return days, true
}

// chineseNewYear 返回某公历年的春节（正月初一）；超出年表范围时返回 false。
func chineseNewYear(year int) (time.Time, bool) {
	if year < lunarBaseYear || year >= lunarBaseYear+len(lunarYearInfo) {
		return time.Time{}, false
	}
	d := time.Date(lunarBaseYear, time.January, 29, 0, 0, 0, 0, time.Local)
	for y := lunarBaseYear; y < year; y++ {
		n, ok := lunarYearLength(y)
		if !ok {
			return time.Time{}, false
		}
		d = d.AddDate(0, 0, n)
	}
	return d, true
}

// predictedEvents 生成当前年与下一年的元旦、春节预测。
// 春节日期超出农历年表范围时跳过春节，不影响元旦。
func predictedEvents(now time.Time) []cachedHolidayEvent {
	var events []cachedHolidayEvent
	for year := now.Year(); year <= now.Year()+1; year++ {
		events = append(events, newYearArrangement(year)...)
		if cny, ok := chineseNewYear(year); ok {
			events = append(events, springFestivalArrangement(cny)...)
		}
	}
	return normalizeEvents(events)
}

// newYearArrangement 预测某年元旦的放假与调休。
// 周一 / 周五 / 周六 / 周日与周末连休 3 天，不调休；
// 周二向前借周日，节前周六补班；周三只放当天；周四向后借周六，节后周日补班。
func newYearArrangement(year int) []cachedHolidayEvent {
	jan1 := time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local)
	switch jan1.Weekday() {
	case time.Monday:
		// 周六、周日、周一
		return arrangement("元旦", prevWeekday(jan1, time.Saturday), 3)
	case time.Tuesday:
		// 周日、周一、周二；前一个周六补班
		start := jan1.AddDate(0, 0, -2)
		return arrangement("元旦", start, 3, prevWeekday(start, time.Saturday))
	case time.Wednesday:
		return arrangement("元旦", jan1, 1)
	case time.Thursday:
		// 周四、周五、周六；后一个周日补班
		end := jan1.AddDate(0, 0, 2)
		return arrangement("元旦", jan1, 3, nextWeekday(end, time.Sunday))
	case time.Friday, time.Saturday:
		// 周五、周六、周日 / 周六、周日、周一
		return arrangement("元旦", jan1, 3)
	default: // time.Sunday
		// 周六、周日、周一
		return arrangement("元旦", jan1.AddDate(0, 0, -1), 3)
	}
}

// springFestivalArrangement 按年初一的星期预测春节放假与调休。
// 规则来自 2025–2027 的官方安排，只依赖年初一是周几：
//   - 周一：除夕起 9 天，节前周六、节后周六补班；
//   - 周二：同 2026，除夕前一天（周日）起 9 天，节前周六、节后周六补班；
//   - 周三、四、五：除夕起 8 天，节前周日、节后周六补班；
//   - 周六：同 2027，除夕起 9 天，节前周日、节后周日补班；
//   - 周日：除夕起 8 天，节后周日补班。
func springFestivalArrangement(cny time.Time) []cachedHolidayEvent {
	eve := cny.AddDate(0, 0, -1)
	switch cny.Weekday() {
	case time.Monday, time.Tuesday:
		start := eve
		if cny.Weekday() == time.Tuesday {
			start = eve.AddDate(0, 0, -1)
		}
		return arrangement("春节", start, 9,
			prevWeekday(start, time.Saturday),
			nextWeekday(start.AddDate(0, 0, 8), time.Saturday))
	case time.Wednesday, time.Thursday, time.Friday:
		return arrangement("春节", eve, 8,
			prevWeekday(eve, time.Sunday),
			nextWeekday(eve.AddDate(0, 0, 7), time.Saturday))
	case time.Saturday:
		return arrangement("春节", eve, 9,
			prevWeekday(eve, time.Sunday),
			nextWeekday(eve.AddDate(0, 0, 8), time.Sunday))
	default: // time.Sunday
		return arrangement("春节", eve, 8,
			nextWeekday(eve.AddDate(0, 0, 7), time.Sunday))
	}
}

// arrangement 生成一段放假安排：start 起连续 days 天为放假日，
// workdays 为调休上班日，类型分别记为 rest 与 work。
func arrangement(name string, start time.Time, days int, workdays ...time.Time) []cachedHolidayEvent {
	events := make([]cachedHolidayEvent, 0, days+len(workdays))
	for i := 0; i < days; i++ {
		events = append(events, cachedHolidayEvent{
			Date: start.AddDate(0, 0, i).Format(time.DateOnly),
			Name: name,
			Type: "rest",
		})
	}
	for _, d := range workdays {
		events = append(events, cachedHolidayEvent{
			Date: d.Format(time.DateOnly),
			Name: name,
			Type: "work",
		})
	}
	return events
}

// prevWeekday 返回 from 之前最近的指定星期。
func prevWeekday(from time.Time, wd time.Weekday) time.Time {
	d := from.AddDate(0, 0, -1)
	for d.Weekday() != wd {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

// nextWeekday 返回 from 之后最近的指定星期。
func nextWeekday(from time.Time, wd time.Weekday) time.Time {
	d := from.AddDate(0, 0, 1)
	for d.Weekday() != wd {
		d = d.AddDate(0, 0, 1)
	}
	return d
}
