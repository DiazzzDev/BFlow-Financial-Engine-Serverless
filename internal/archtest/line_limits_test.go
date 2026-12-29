package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

func TestSelectedProductionFunctionsStayWithin60Lines(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	selected := map[string]string{
		"internal/platform/effects/wallet_invitation_email.go": "Send",
		"internal/authn/jwt.go":                                "Verify",
		"internal/platform/apigw/dispatcher.go":                "Handle",
	}
	for name, function := range selected {
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, filepath.Join(root, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		checkFunctionLimit(t, files, name, function, file)
	}
}

func checkFunctionLimit(t *testing.T, files *token.FileSet, name, target string, file *ast.File) {
	t.Helper()
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != target {
			continue
		}
		lines := files.Position(function.End()).Line - files.Position(function.Pos()).Line + 1
		if lines > 60 {
			t.Errorf("%s function %s has %d lines; limit is 60", name, target, lines)
		}
		return
	}
	t.Errorf("%s function %s not found", name, target)
}
