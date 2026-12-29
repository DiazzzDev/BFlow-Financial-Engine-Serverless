package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/diazzzdev/bflow-serverless"

var domainPackages = map[string]bool{
	"budgets": true, "categories": true, "contact": true, "dashboard": true,
	"legal": true, "maintenance": true, "notifications": true, "plans": true, "polar": true, "subscriptions": true,
	"files": true, "receipts": true, "recurring": true, "transactions": true, "transfers": true, "users": true,
	"wallets": true, "gmail": true,
}

var commandDomains = map[string]string{
	"auth": "session", "authz": "authn", "budgets": "budgets", "budgets-write": "budgets",
	"categories": "categories", "categories-write": "categories", "contact": "contact",
	"dashboard": "dashboard", "expenses-write": "transactions", "incomes-write": "transactions",
	"gmail": "gmail", "gmail-auto-sync": "gmail", "gmail-import": "gmail", "gmail-jobs": "gmail",
	"files": "files", "receipts": "receipts", "receipt-ocr-request": "receipts", "receipt-ocr-result": "receipts",
	"legal": "legal", "maintenance": "maintenance", "notifications": "notifications",
	"plans": "plans", "recurring": "recurring", "subscription-reminders": "subscriptions", "subscription-webhooks": "polar", "subscriptions-jobs": "subscriptions", "subscriptions-write": "subscriptions", "transactions": "transactions",
	"transfers": "transfers", "transfers-write": "transfers", "users": "users", "wallets": "wallets", "wallets-write": "wallets",
}

var commandDomainBridges = map[string]map[string]bool{
	// Receipt and Gmail OCR share the existing Textract completion queue.
	"receipt-ocr-result": {"gmail": true},
}

func TestProductionImportBoundaries(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	var violations []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		violations = append(violations, inspectFile(root, path)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range violations {
		t.Error(violation)
	}
}

func inspectFile(root, path string) []string {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return []string{path + ": parse: " + err.Error()}
	}
	relative, _ := filepath.Rel(root, path)
	parts := strings.Split(filepath.ToSlash(relative), "/")
	imports := importedPaths(file)
	violations := make([]string, 0)
	if len(parts) >= 3 && parts[0] == "internal" {
		violations = append(violations, inspectInternalFile(parts, path, imports)...)
	}
	if len(parts) >= 3 && parts[0] == "cmd" {
		violations = append(violations, inspectCommand(parts[1], path, imports)...)
	}
	return violations
}

func inspectInternalFile(parts []string, file string, imports []string) []string {
	owner := parts[1]
	violations := make([]string, 0)
	for _, imported := range imports {
		importedDomain := internalDomain(imported)
		if owner == "platform" && importedDomain != "" {
			violations = append(violations, file+": platform imports domain "+imported)
		}
		if domainPackages[owner] && importedDomain != "" && importedDomain != owner {
			violations = append(violations, file+": domain imports domain "+imported)
		}
		if owner != "polar" && isServiceFile(file) && forbiddenServiceImport(imported) {
			violations = append(violations, file+": service imports forbidden dependency "+imported)
		}
		if isHandlerFile(file) && strings.HasPrefix(imported, "github.com/jackc/pgx") {
			violations = append(violations, file+": handler imports pgx")
		}
	}
	return violations
}

func inspectCommand(command, file string, imports []string) []string {
	domain := commandDomains[command]
	violations := make([]string, 0)
	for _, imported := range imports {
		importedDomain := internalDomain(imported)
		if importedDomain == "" || importedDomain == domain || importedDomain == "platform" || importedDomain == "authz" || importedDomain == "authn" || commandDomainBridges[command][importedDomain] {
			continue
		}
		violations = append(violations, file+": command imports outside its domain/platform/authz set: "+imported)
	}
	return violations
}

func importedPaths(file *ast.File) []string {
	imports := make([]string, 0, len(file.Imports))
	for _, item := range file.Imports {
		value, err := strconv.Unquote(item.Path.Value)
		if err == nil {
			imports = append(imports, value)
		}
	}
	return imports
}

func internalDomain(importPath string) string {
	prefix := modulePath + "/internal/"
	if !strings.HasPrefix(importPath, prefix) {
		return ""
	}
	parts := strings.Split(strings.TrimPrefix(importPath, prefix), "/")
	if domainPackages[parts[0]] {
		return parts[0]
	}
	return ""
}

func isServiceFile(path string) bool {
	name := filepath.Base(path)
	return strings.Contains(name, "service")
}

func isHandlerFile(path string) bool {
	name := filepath.Base(path)
	return strings.Contains(name, "handler")
}

func forbiddenServiceImport(importPath string) bool {
	if strings.HasPrefix(importPath, "github.com/jackc/pgx") || strings.HasPrefix(importPath, "github.com/aws/aws-lambda-go") {
		return true
	}
	return false
}
