package readapi

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRouteTablesMatchTerraform(t *testing.T) {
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
	block := source[start : start+end]
	pattern := regexp.MustCompile(`(?m)^\s*"([^"]+)"\s*=\s*"([^"]+)"\s*$`)
	terraformRoutes := make(map[string]Domain)
	for _, match := range pattern.FindAllStringSubmatch(block, -1) {
		if match[2] == "categories" || match[2] == "notifications" || match[2] == "wallets" ||
			match[2] == "transactions" || match[2] == "budgets" || match[2] == "dashboard" {
			continue
		}
		terraformRoutes[match[1]] = Domain(match[2])
	}

	goRoutes := make(map[string]Domain)
	for domain, handlers := range routeTables {
		for routeKey, handler := range handlers {
			if handler == nil {
				t.Errorf("route %q has no handler", routeKey)
			}
			if previous, exists := goRoutes[routeKey]; exists {
				t.Errorf("route %q is assigned to both %q and %q", routeKey, previous, domain)
			}
			goRoutes[routeKey] = domain
		}
	}
	if len(goRoutes) != len(terraformRoutes) {
		t.Fatalf("route count differs: Go=%d Terraform=%d", len(goRoutes), len(terraformRoutes))
	}
	for routeKey, domain := range terraformRoutes {
		if got, exists := goRoutes[routeKey]; !exists || got != domain {
			t.Errorf("route %q domain = %q, present=%t; Terraform domain = %q", routeKey, got, exists, domain)
		}
	}
}
