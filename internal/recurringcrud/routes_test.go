package recurringcrud

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRoutesMatchTerraform(t *testing.T) {
	routes := NewHandler(nil, nil).routes()
	terraform, err := os.ReadFile(filepath.Join("..", "..", "terraform", "write-path.tf"))
	if err != nil {
		t.Fatalf("read Terraform write routes: %v", err)
	}
	source := string(terraform)
	start := strings.Index(source, "write_routes_v1 = {")
	if start < 0 {
		t.Fatal("Terraform write_routes_v1 map not found")
	}
	end := strings.Index(source[start:], "\n  }")
	if end < 0 {
		t.Fatal("Terraform write_routes_v1 map is not closed")
	}
	pattern := regexp.MustCompile(`(?m)^\s*"([^"]+)"\s*=\s*"recurring-crud"\s*$`)
	terraformRoutes := make(map[string]bool)
	for _, match := range pattern.FindAllStringSubmatch(source[start:start+end], -1) {
		terraformRoutes[match[1]] = true
	}
	if len(terraformRoutes) != len(routes) {
		t.Fatalf("recurring route count differs: Go=%d Terraform=%d", len(routes), len(terraformRoutes))
	}
	for route := range routes {
		if !terraformRoutes[route] {
			t.Errorf("Go recurring route %q is missing in Terraform", route)
		}
	}
}
