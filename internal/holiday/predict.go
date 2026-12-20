package holiday

import "time"

// 本地预测：在官方数据与本地文件都缺失时兜底，按公历固定日期、农历或节气推算日期，
// 再据此推测放假区间与调休。所有结果都只是保守推测，不代表国务院最终公布的安排。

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
