package timex

import "time"

const BusinessTimezone = "America/El_Salvador"

func LoadBusinessLocation() (*time.Location, error) {
	return time.LoadLocation(BusinessTimezone)
}

func BusinessMonthRange(now time.Time, location *time.Location) (time.Time, time.Time) {
	localNow := now.In(location)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, location)
	start := today.AddDate(0, 0, 1-today.Day())
	return start, today
}

func CalendarMonthRange(now time.Time, location *time.Location) (time.Time, time.Time) {
	localNow := now.In(location)
	start := time.Date(localNow.Year(), localNow.Month(), 1, 0, 0, 0, 0, location)
	end := start.AddDate(0, 1, -1)
	return start, end
}
