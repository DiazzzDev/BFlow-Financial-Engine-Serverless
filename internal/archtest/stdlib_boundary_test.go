package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestJSONAndUUIDImportsStayBehindStandardBoundaries(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	var violations []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "dist") {
			if err != nil {
				return err
			}
			return filepath.SkipDir
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}
		violations = append(violations, forbiddenJSONAndUUIDImports(root, path)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	violations = append(violations, externalUUIDModules(root)...)
	for _, violation := range violations {
		t.Error(violation)
	}
}

func forbiddenJSONAndUUIDImports(root, path string) []string {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return []string{path + ": parse imports: " + err.Error()}
	}
	relative, _ := filepath.Rel(root, path)
	insideCodec := strings.HasPrefix(filepath.ToSlash(relative), "internal/platform/jsonx/")
	var violations []string
	for _, imported := range file.Imports {
		value, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			continue
		}
		if isJSONCodec(value) && !insideCodec {
			violations = append(violations, relative+": JSON standard package must be imported through internal/platform/jsonx: "+value)
		}
		if isExternalUUIDPath(value) {
			violations = append(violations, relative+": external UUID package is forbidden: "+value)
		}
	}
	return violations
}

func isJSONCodec(importPath string) bool {
	return importPath == "encoding/json" || strings.HasPrefix(importPath, "encoding/json/")
}

func isExternalUUIDPath(module string) bool {
	if module == "uuid" {
		return false
	}
	for _, segment := range strings.Split(strings.ToLower(module), "/") {
		if strings.Contains(segment, "uuid") {
			return true
		}
	}
	return false
}

func externalUUIDModules(root string) []string {
	content, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return []string{"read go.mod: " + err.Error()}
	}
	var violations []string
	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(strings.SplitN(line, "//", 2)[0])
		for _, field := range fields {
			if isExternalUUIDPath(field) {
				violations = append(violations, "go.mod contains an external UUID module: "+field)
			}
		}
	}
	return violations
}
