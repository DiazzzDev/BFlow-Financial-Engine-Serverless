package paging

import (
	"net/url"
	"reflect"
	"strings"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

func TestParseRequestDefaultsAndSort(t *testing.T) {
	request, err := ParseRequest(url.Values{
		"sort": {"name,desc", "createdAt"},
	})
	if err != nil {
		t.Fatalf("ParseRequest() error = %v", err)
	}
	want := Request{
		Number: 0,
		Size:   DefaultPageSize,
		Sort: []SortOrder{
			{Property: "name"},
			{Property: "createdAt", Ascending: true},
		},
	}
	if !reflect.DeepEqual(request, want) {
		t.Fatalf("ParseRequest() = %#v, want %#v", request, want)
	}
}

func TestParseRequestRejectsInvalidPageSizeAndSort(t *testing.T) {
	tests := []struct {
		name   string
		values url.Values
		want   string
	}{
		{name: "negative page", values: url.Values{"page": {"-1"}}, want: "page must be a non-negative integer"},
		{name: "zero size", values: url.Values{"size": {"0"}}, want: "size must be between 1 and 2000"},
		{name: "too large size", values: url.Values{"size": {"2001"}}, want: "size must be between 1 and 2000"},
		{name: "missing sort property", values: url.Values{"sort": {",asc"}}, want: "sort property is required"},
		{name: "invalid direction", values: url.Values{"sort": {"name,sideways"}}, want: "sort direction must be asc or desc"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseRequest(test.values)
			if err == nil || err.Error() != test.want {
				t.Fatalf("ParseRequest() error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestPageResponseJSONShape(t *testing.T) {
	request := Request{Number: 1, Size: 2, Sort: []SortOrder{{Property: "name", Ascending: true}}}
	response := NewResponse([]string{"second"}, 3, 1, request)
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("marshal PageResponse: %v", err)
	}
	for _, field := range []string{
		`"pageNumber":1`, `"pageSize":2`, `"offset":2`, `"totalPages":2`,
		`"totalElements":3`, `"last":true`, `"first":false`, `"empty":false`,
	} {
		if !strings.Contains(string(encoded), field) {
			t.Errorf("PageResponse JSON %s does not contain %s", encoded, field)
		}
	}
}

func TestSQLOrderUsesOnlyWhitelistedColumns(t *testing.T) {
	columns := map[string]string{"name": "w.name", "createdat": "w.created_at"}
	got, err := SQLOrder([]SortOrder{
		{Property: "NAME", Ascending: true},
		{Property: "createdAt"},
	}, columns)
	if err != nil {
		t.Fatalf("SQLOrder() error = %v", err)
	}
	if want := " ORDER BY w.name ASC, w.created_at DESC"; got != want {
		t.Fatalf("SQLOrder() = %q, want %q", got, want)
	}
	if _, err := SQLOrder([]SortOrder{{Property: "name; DROP TABLE wallets"}}, columns); err == nil {
		t.Fatal("SQLOrder() accepted a property outside the whitelist")
	}
}
