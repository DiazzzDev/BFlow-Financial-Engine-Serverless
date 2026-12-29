package polar

import (
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/jackc/pgx/v5/pgtype"
)

func object(data map[string]json.RawMessage, key string) map[string]json.RawMessage {
	var result map[string]json.RawMessage
	_ = json.Unmarshal(data[key], &result)
	return result
}

func value(data map[string]json.RawMessage, key string) string {
	var result string
	_ = json.Unmarshal(data[key], &result)
	return result
}

func text(data map[string]json.RawMessage, key string) string {
	return strings.TrimSpace(value(data, key))
}

func parseInstant(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil
	}
	return &parsed
}

func instantOr(value string, fallback *time.Time) *time.Time {
	if parsed := parseInstant(value); parsed != nil {
		return parsed
	}
	return fallback
}

func stringOr(value string, fallback *string) *string {
	if value != "" {
		return &value
	}
	return fallback
}

func validUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	compact := strings.ReplaceAll(value, "-", "")
	if len(compact) != 32 {
		return false
	}
	for _, char := range compact {
		if !strings.ContainsRune("0123456789abcdefABCDEF", char) {
			return false
		}
	}
	return true
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func timePointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}
