//go:build ignore

package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	paths := os.Args[1:]
	if len(paths) == 0 {
		paths = []string{"internal", "cmd"}
	}
	failed := false
	for _, path := range paths {
		err := filepath.WalkDir(path, func(name string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || !strings.HasSuffix(name, ".go") {
				return nil
			}
			data, err := os.ReadFile(name)
			if err != nil || !bytes.Contains(data, []byte("errorprefix")) {
				return err
			}
			positions := token.NewFileSet()
			file, err := parser.ParseFile(positions, name, data, 0)
			if err != nil {
				return err
			}
			imports := map[string]bool{}
			for _, imported := range file.Imports {
				path, err := strconv.Unquote(imported.Path.Value)
				if err != nil || path != "github.com/ziyan/teanode/internal/util/errorprefix" {
					continue
				}
				alias := "errorprefix"
				if imported.Name != nil {
					alias = imported.Name.Name
				}
				imports[alias] = true
			}
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				var constructor string
				switch function := call.Fun.(type) {
				case *ast.SelectorExpr:
					receiver, ok := function.X.(*ast.Ident)
					if !ok || !imports[receiver.Name] {
						return true
					}
					constructor = function.Sel.Name
				case *ast.Ident:
					if file.Name.Name != "errorprefix" && !imports["."] {
						return true
					}
					constructor = function.Name
				}
				if constructor != "New" && constructor != "Errorf" {
					return true
				}
				prefix := file.Name.Name + ": "
				valid := false
				if len(call.Args) > 0 {
					if literal, ok := call.Args[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
						value, err := strconv.Unquote(literal.Value)
						valid = err == nil && strings.HasPrefix(value, prefix)
					}
				}
				if !valid {
					fmt.Fprintf(os.Stderr, "%s: errorprefix.%s needs literal package prefix %q\n", positions.Position(call.Pos()), constructor, prefix)
					failed = true
				}
				return true
			})
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}
