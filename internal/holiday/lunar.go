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
// 用来推算春节和端午的公历日期。
var lunarYearInfo = []uint32{
	0x0a6e6, // 2025
	0x0a4e0, // 2026
	0x0d260, // 2027
	0x0ea65, // 2028
	0x0d530, // 2029
	0x05aa0, // 2030
	0x076a3, // 2031
	0x096d0, // 2032
	0x04afb, // 2033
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
	0x092e0, // 2060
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

// lunarDaysBeforeMonth 累计指定常规月之前的天数，含落在之前的闰月。
// month 为 13 时累计整年；闰月排在同名常规月之后。
func lunarDaysBeforeMonth(info uint32, month int) int {
	days := 29 * (month - 1)
	for m := 1; m < month; m++ {
		if info&(0x8000>>(m-1)) != 0 {
			days++
		}
	}
	if leap := int(info & 0xf); leap != 0 && leap < month {
		days += 29 + int(info>>16&1)
	}
	return days
}

// chineseNewYear 返回某公历年的春节（正月初一）；超出年表范围时返回 false。
func chineseNewYear(year int) (time.Time, bool) {
	if year < lunarBaseYear || year >= lunarBaseYear+len(lunarYearInfo) {
		return time.Time{}, false
	}
	d := time.Date(lunarBaseYear, time.January, 29, 0, 0, 0, 0, time.Local)
	for _, info := range lunarYearInfo[:year-lunarBaseYear] {
		d = d.AddDate(0, 0, lunarDaysBeforeMonth(info, 13))
	}
	return d, true
}

// predictedEvents 生成当前年与下一年的本地预测。
// 元旦、春节、端午、清明预测放假与调休；劳动节、国庆节、中秋节暂时只预测日期，
// 视作不放假（festival）。
// 春节、端午、中秋超出农历年表范围时跳过；清明超出节气表范围时跳过。
func predictedEvents(now time.Time) []cachedHolidayEvent {
	var events []cachedHolidayEvent
	for year := now.Year(); year <= now.Year()+1; year++ {
		events = append(events, newYearArrangement(year)...)
		events = append(events, festivalEvent("劳动节", time.Date(year, time.May, 1, 0, 0, 0, 0, time.Local)))
		events = append(events, festivalEvent("国庆节", time.Date(year, time.October, 1, 0, 0, 0, 0, time.Local)))
		if qm, ok := qingmingDate(year); ok {
			events = append(events, singleDayHolidayArrangement("清明节", qm)...)
		}
		if cny, ok := chineseNewYear(year); ok {
			events = append(events, springFestivalArrangement(cny)...)
			if duanwu, ok := lunarFifthMonthFifth(year, cny); ok {
				events = append(events, singleDayHolidayArrangement("端午节", duanwu)...)
			}
			if midAutumn, ok := lunarMonthDay(year, 8, 15, cny); ok {
				events = append(events, festivalEvent("中秋节", midAutumn))
			}
		}
	}
	return normalizeEvents(events)
}

// festivalEvent 构造一个只有日期、不涉及放假的节日事件。
func festivalEvent(name string, day time.Time) cachedHolidayEvent {
	return cachedHolidayEvent{Date: day.Format(time.DateOnly), Name: name, Type: "festival"}
}

// lunarMonthDay 返回农历某年某月某日的公历日期；超出农历年表范围时 ok=false。
// cny 是同一农历年的正月初一，由调用方算好传入，避免重复推算。
func lunarMonthDay(year, month, day int, cny time.Time) (time.Time, bool) {
	if year < lunarBaseYear || year >= lunarBaseYear+len(lunarYearInfo) {
		return time.Time{}, false
	}
	days := lunarDaysBeforeMonth(lunarYearInfo[year-lunarBaseYear], month)
	return cny.AddDate(0, 0, days+day-1), true
}

// lunarFifthMonthFifth 返回农历五月初五（端午节）的公历日期。
func lunarFifthMonthFifth(year int, cny time.Time) (time.Time, bool) {
	return lunarMonthDay(year, 5, 5, cny)
}

// newYearArrangement 预测某年元旦的放假与调休。
// 周一 / 周五 / 周六 / 周日与周末连休 3 天，不调休；
// 周二向前借周日，节前周六补班；周三只放当天；周四向后借周六，节后周日补班。
func newYearArrangement(year int) []cachedHolidayEvent {
	jan1 := time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local)
	return singleDayHolidayArrangement("元旦", jan1)
}

// singleDayHolidayArrangement 预测一个单日节假日的调休。
// 规则是一个保守的本地兜底，不代表国务院最终公布的年度安排。
func singleDayHolidayArrangement(name string, day time.Time) []cachedHolidayEvent {
	switch day.Weekday() {
	case time.Monday:
		// 周六、周日、周一
		return arrangement(name, prevWeekday(day, time.Saturday), 3)
	case time.Tuesday:
		// 周日、周一、周二；前一个周六补班
		start := day.AddDate(0, 0, -2)
		return arrangement(name, start, 3, prevWeekday(start, time.Saturday))
	case time.Wednesday:
		return arrangement(name, day, 1)
	case time.Thursday:
		// 周四、周五、周六；后一个周日补班
		end := day.AddDate(0, 0, 2)
		return arrangement(name, day, 3, nextWeekday(end, time.Sunday))
	case time.Friday, time.Saturday:
		// 周五、周六、周日 / 周六、周日、周一
		return arrangement(name, day, 3)
	default: // time.Sunday
		// 周六、周日、周一
		return arrangement(name, day.AddDate(0, 0, -1), 3)
	}
}

// springFestivalArrangement 按年初一的星期预测春节放假与调休。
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
