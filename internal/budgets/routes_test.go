package budgets

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRoutesMatchTerraformBudgetRoutes(t *testing.T) {
	terraform, err := os.ReadFile(filepath.Join("..", "..", "terraform", "main.tf"))
	if err != nil {
		t.Fatalf("read Terraform: %v", err)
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
	pattern := regexp.MustCompile(`(?m)^\s*"([^"]+)"\s*=\s*"budgets"\s*$`)
	want := make(map[string]bool)
	for _, match := range pattern.FindAllStringSubmatch(block, -1) {
		want[match[1]] = true
	}
	got := NewHandler(nil, nil).routes()
	if len(got) != len(want) {
		t.Fatalf("budget route count Go=%d Terraform=%d", len(got), len(want))
	}
	for key, route := range got {
		if !want[key] {
			t.Errorf("route %q not assigned to budgets in Terraform", key)
		}
		if route.Handle == nil || route.MapError == nil {
			t.Errorf("route %q has an incomplete dispatcher route", key)
		}
	}
}
