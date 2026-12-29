package timex

import (
	"database/sql"
	"fmt"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

type InstantTime time.Time

func (value InstantTime) MarshalJSON() ([]byte, error) {
	instant := time.Time(value).UTC()
	nanoseconds := instant.Nanosecond()
	layout := "2006-01-02T15:04:05Z"
	switch {
	case nanoseconds == 0:
	case nanoseconds%1_000_000 == 0:
		layout = "2006-01-02T15:04:05.000Z"
	case nanoseconds%1_000 == 0:
		layout = "2006-01-02T15:04:05.000000Z"
	default:
		layout = "2006-01-02T15:04:05.000000000Z"
	}
	return json.Marshal(instant.Format(layout))
}

func (value *InstantTime) Scan(source any) error {
	switch typed := source.(type) {
	case time.Time:
		*value = InstantTime(typed)
		return nil
	case string:
		parsed, err := time.Parse(time.RFC3339Nano, typed)
		if err != nil {
			return fmt.Errorf("parse PostgreSQL instant: %w", err)
		}
		*value = InstantTime(parsed)
		return nil
	case []byte:
		parsed, err := time.Parse(time.RFC3339Nano, string(typed))
		if err != nil {
			return fmt.Errorf("parse PostgreSQL instant: %w", err)
		}
		*value = InstantTime(parsed)
		return nil
	default:
		return fmt.Errorf("cannot scan PostgreSQL instant from %T", source)
	}
}

var _ sql.Scanner = (*InstantTime)(nil)
