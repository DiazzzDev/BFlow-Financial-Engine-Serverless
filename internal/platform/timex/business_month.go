package timex

import "time"

// BusinessTimezone is the calendar timezone used by business-month calculations.
const BusinessTimezone = "America/El_Salvador"

// LoadBusinessLocation loads the configured business timezone from the system database.
func LoadBusinessLocation() (*time.Location, error) {
	return time.LoadLocation(BusinessTimezone)
}

// BusinessMonthRange returns the first day and current day in the business month.
func BusinessMonthRange(now time.Time, location *time.Location) (time.Time, time.Time) {
	localNow := now.In(location)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, location)
	start := today.AddDate(0, 0, 1-today.Day())
	return start, today
}

// CalendarMonthRange returns the first and last dates of the local calendar month.
func CalendarMonthRange(now time.Time, location *time.Location) (time.Time, time.Time) {
	localNow := now.In(location)
	start := time.Date(localNow.Year(), localNow.Month(), 1, 0, 0, 0, 0, location)
	end := start.AddDate(0, 1, -1)
	return start, end
}
