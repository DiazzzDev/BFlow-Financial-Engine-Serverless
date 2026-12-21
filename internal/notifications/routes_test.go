package notifications

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRoutesMatchTerraform(t *testing.T) {
	routes := NewHandler(nil, nil).routes()
	terraform, err := os.ReadFile(filepath.Join("..", "..", "terraform", "main.tf"))
	if err != nil {
		t.Fatalf("read Terraform routes: %v", err)
	}
	source := string(terraform)
	start := strings.Index(source, "read_routes = {")
	if start < 0 {
		t.Fatal("Terraform read_routes map not found")
	}
	end := strings.Index(source[start:], "\n  }")
	if end < 0 {
		t.Fatal("Terraform read_routes map is not closed")
	}
	pattern := regexp.MustCompile(`(?m)^\s*"([^"]+)"\s*=\s*"([^"]+)"\s*$`)
	terraformKeys := make(map[string]bool)
	for _, match := range pattern.FindAllStringSubmatch(source[start:start+end], -1) {
		if match[2] == "notifications" {
			terraformKeys[match[1]] = true
		}
	}
	if len(terraformKeys) != len(routes) {
		t.Fatalf("notification route count differs: Go=%d Terraform=%d", len(routes), len(terraformKeys))
	}
	for routeKey := range routes {
		if !terraformKeys[routeKey] {
			t.Errorf("Go notification route %q is missing in Terraform", routeKey)
		}
	}
}
