package recurringcrud

import (
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

func firstExecutionDate(start, today time.Time, frequency string, interval int) (time.Time, error) {
	start, today = dateOnly(start), dateOnly(today)
	if !start.Before(today) || frequency == "ONCE" {
		return start, nil
	}
	step := int64(interval)
	days := calendarDaysBetween(start, today)
	switch frequency {
	case "DAILY":
		return start.AddDate(0, 0, int(nextMultiple(days, step))), nil
	case "WEEKLY":
		return start.AddDate(0, 0, int(nextMultiple(days, step*7))), nil
	case "MONTHLY":
		return advanceCalendar(start, today, interval, true), nil
	case "YEARLY":
		return advanceCalendar(start, today, interval, false), nil
	default:
		return time.Time{}, fmt.Errorf("unsupported recurring frequency %q", frequency)
	}
}

func calendarDaysBetween(start, end time.Time) int64 {
	startUTC := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	endUTC := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	return int64(endUTC.Sub(startUTC).Hours() / 24)
}

func advanceCalendar(start, today time.Time, interval int, monthly bool) time.Time {
	elapsed := int64(today.Year() - start.Year())
	if monthly {
		elapsed = elapsed*12 + int64(today.Month()-start.Month())
		if today.Day() < start.Day() {
			elapsed--
		}
	} else if today.Month() < start.Month() || (today.Month() == start.Month() && today.Day() < start.Day()) {
		elapsed--
	}
	step := int64(interval)
	units := nextMultiple(elapsed, step)
	candidate := addCalendarUnits(start, int(units), monthly)
	for candidate.Before(today) {
		candidate = addCalendarUnits(candidate, interval, monthly)
	}
	return candidate
}

func addCalendarUnits(date time.Time, count int, monthly bool) time.Time {
	if monthly {
		return timex.AddMonthsClamped(date, count)
	}
	return timex.AddYearsClamped(date, count)
}

func nextMultiple(elapsed, interval int64) int64 {
	return ((elapsed + interval - 1) / interval) * interval
}

func dateOnly(value time.Time) time.Time {
	year, month, day := value.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, value.Location())
}
