package recurring

import (
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

// Advance performs the corresponding operation for this package.
func Advance(current, today time.Time, frequency string, interval int, endDate *time.Time) (ScheduleState, error) {
	current = dateOnly(current)
	today = dateOnly(today)
	if frequency == "ONCE" {
		return ScheduleState{NextDate: current, Active: false}, nil
	}
	if interval < 1 || interval > 365 {
		return ScheduleState{}, fmt.Errorf("recurring interval %d is outside 1..365", interval)
	}
	next, err := nextDate(current, frequency, interval)
	if err != nil {
		return ScheduleState{}, err
	}
	for !next.After(today) {
		advanced, err := nextDate(next, frequency, interval)
		if err != nil {
			return ScheduleState{}, err
		}
		if !advanced.After(next) {
			return ScheduleState{}, fmt.Errorf("recurring %s schedule did not advance", frequency)
		}
		next = advanced
	}
	active := endDate == nil || !dateOnly(*endDate).Before(next)
	return ScheduleState{NextDate: next, Active: active}, nil
}

func nextDate(current time.Time, frequency string, interval int) (time.Time, error) {
	switch frequency {
	case "DAILY":
		return current.AddDate(0, 0, interval), nil
	case "WEEKLY":
		return current.AddDate(0, 0, interval*7), nil
	case "MONTHLY":
		return timex.AddMonthsClamped(current, interval), nil
	case "YEARLY":
		return timex.AddYearsClamped(current, interval), nil
	default:
		return time.Time{}, fmt.Errorf("unsupported recurring frequency %q", frequency)
	}
}

func dateOnly(value time.Time) time.Time {
	year, month, day := value.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, value.Location())
}
