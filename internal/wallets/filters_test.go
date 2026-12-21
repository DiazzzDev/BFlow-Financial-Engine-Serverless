package wallets

import (
	"net/url"
	"testing"
)

func TestParseFilterNormalizesSupportedValues(t *testing.T) {
	filter, err := parseFilter(url.Values{
		"query": {"  travel  "},
		"role":  {"owner"},
		"scope": {"shared"},
	})
	if err != nil {
		t.Fatalf("parseFilter() error = %v", err)
	}
	if filter.Query != "travel" || filter.Role == nil || *filter.Role != "OWNER" ||
		filter.Scope == nil || *filter.Scope != "SHARED" {
		t.Fatalf("parseFilter() = %#v", filter)
	}
}

func TestParseFilterRejectsUnsupportedRoleAndScope(t *testing.T) {
	for _, values := range []url.Values{
		{"role": {"ADMIN"}},
		{"scope": {"ALL"}},
	} {
		if _, err := parseFilter(values); err == nil {
			t.Errorf("parseFilter(%v) expected an error", values)
		}
	}
}
