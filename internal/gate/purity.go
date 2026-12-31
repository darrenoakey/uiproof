package gate

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// checkPure refuses transition packages that could behave differently in the
// application than in the proof. They may import only each other, and may not
// have variables, goroutines, channels, compiler directives, build variants or
// anything but plain Go files.
func checkPure(root, module string, packages []string) error {
	allowed := map[string]bool{}
	for _, path := range packages {
		allowed[module+"/"+path] = true
	}
	for _, path := range packages {
		entries, err := os.ReadDir(filepath.Join(root, path))
		if err != nil {
			return err
		}
		sources := 0
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, ".md") || name == "goproof.spec.json" {
				continue
			}
			if !strings.HasSuffix(name, ".go") || strings.Contains(name, "_") {
				return fmt.Errorf("escape hatch: %s/%s is not a plain Go file built the same way everywhere", path, name)
			}
			if err := checkPureFile(filepath.Join(root, path, name), allowed); err != nil {
				return fmt.Errorf("escape hatch: %s/%s:%w", path, name, err)
			}
			sources++
		}
		if sources == 0 {
			return fmt.Errorf("transition package %s has no Go files", path)
		}
	}
	return nil
}

func checkPureFile(path string, allowed map[string]bool) error {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	var problem error
	refuse := func(at token.Pos, what string) {
		if problem == nil {
			problem = fmt.Errorf("%d: %s", files.Position(at).Line, what)
		}
	}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, "//go:") || strings.HasPrefix(comment.Text, "// +build") || strings.HasPrefix(comment.Text, "//line ") {
				refuse(comment.Pos(), "directive "+comment.Text)
			}
		}
	}
	for _, spec := range file.Imports {
		if name, err := strconv.Unquote(spec.Path.Value); err != nil || !allowed[name] {
			refuse(spec.Pos(), "import "+spec.Path.Value+" is not a transition package")
		}
	}
	for _, decl := range file.Decls {
		if general, ok := decl.(*ast.GenDecl); ok && general.Tok == token.VAR {
			refuse(general.Pos(), "package variable")
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.GoStmt, *ast.SelectStmt, *ast.ChanType, *ast.SendStmt:
			refuse(n.Pos(), "concurrency")
		case *ast.MapType:
			refuse(n.Pos(), "map, whose order is not fixed")
		}
		return true
	})
	return problem
}
