package categories

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRoutesMatchTerraform(t *testing.T) {
	routes := NewHandler(nil, nil).routes(false)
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
	var terraformKeys []string
	for _, match := range pattern.FindAllStringSubmatch(source[start:start+end], -1) {
		if match[2] == "categories" {
			terraformKeys = append(terraformKeys, match[1])
		}
	}
	if len(terraformKeys) != len(routes) {
		t.Fatalf("category route count differs: Go=%d Terraform=%d", len(routes), len(terraformKeys))
	}
	for _, routeKey := range terraformKeys {
		if _, exists := routes[routeKey]; !exists {
			t.Errorf("Terraform category route %q is missing in Go", routeKey)
		}
	}
}
