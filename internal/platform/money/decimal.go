package money

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
)

type Decimal string

func (value Decimal) MarshalJSON() ([]byte, error) {
	if value == "" {
		return []byte("0"), nil
	}
	if _, err := strconv.ParseFloat(string(value), 64); err != nil || !json.Valid([]byte(value)) {
		return nil, fmt.Errorf("marshal invalid SQL numeric %q", value)
	}
	return []byte(value), nil
}

func (value *Decimal) Scan(source any) error {
	var text string
	switch typed := source.(type) {
	case string:
		text = typed
	case []byte:
		text = string(typed)
	case nil:
		*value = ""
		return nil
	default:
		return fmt.Errorf("cannot scan SQL numeric from %T", source)
	}
	if _, err := json.Number(text).Float64(); err != nil {
		return fmt.Errorf("scan invalid SQL numeric %q: %w", text, err)
	}
	*value = Decimal(text)
	return nil
}

var _ sql.Scanner = (*Decimal)(nil)
