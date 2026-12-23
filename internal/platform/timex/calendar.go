package timex

import "time"

func AddMonthsClamped(start time.Time, months int) time.Time {
	targetMonth := time.Month(int(start.Month()) + months)
	target := time.Date(start.Year(), targetMonth, 1, start.Hour(), start.Minute(),
		start.Second(), start.Nanosecond(), start.Location())
	lastDay := time.Date(target.Year(), target.Month()+1, 0, 0, 0, 0, 0, target.Location()).Day()
	day := start.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(target.Year(), target.Month(), day, start.Hour(), start.Minute(),
		start.Second(), start.Nanosecond(), start.Location())
}

func AddYearsClamped(start time.Time, years int) time.Time {
	return AddMonthsClamped(start, years*12)
}
