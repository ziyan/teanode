//go:build ignore

// Run with go run scripts/audit-error-text.go [directories]. It lists %s and
// %v arguments and dynamic fmt formats; syntax cannot tell which are errors.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	paths := os.Args[1:]
	if len(paths) == 0 {
		paths = []string{"internal/agent", "internal/api/v1api/apigraph", "internal/cmd"}
	}
	for _, path := range paths {
		if err := filepath.WalkDir(path, inspect); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func inspect(path string, entry os.DirEntry, walkErr error) error {
	if walkErr != nil {
		return walkErr
	}
	if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
		return nil
	}
	positions := token.NewFileSet()
	file, err := parser.ParseFile(positions, path, nil, 0)
	if err != nil {
		return err
	}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if isLogCall(call.Fun) {
			return false
		}
		if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "Error" && len(call.Args) == 0 {
			fmt.Printf("%s Error() %s\n", positions.Position(call.Pos()), render(positions, selector.X))
		}
		foundFormat := false
		for index, argument := range call.Args {
			literal, ok := argument.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				continue
			}
			format, err := strconv.Unquote(literal.Value)
			if err != nil {
				continue
			}
			arguments := call.Args[index+1:]
			foundFormat = true
			for _, position := range textArgumentPositions(format, len(arguments)) {
				value := arguments[position]
				fmt.Printf("%s format-argument %s in %s\n", positions.Position(value.Pos()), render(positions, value), render(positions, call.Fun))
			}
			break
		}
		if !foundFormat {
			if index := dynamicFormatIndex(call.Fun); index >= 0 && index < len(call.Args) {
				for _, value := range call.Args[index+1:] {
					fmt.Printf("%s dynamic-format-argument %s in %s\n", positions.Position(value.Pos()), render(positions, value), render(positions, call.Fun))
				}
			}
		}
		return true
	})
	return nil
}

func dynamicFormatIndex(function ast.Expr) int {
	selector, ok := function.(*ast.SelectorExpr)
	if !ok {
		return -1
	}
	packageName, ok := selector.X.(*ast.Ident)
	if !ok || packageName.Name != "fmt" {
		return -1
	}
	switch selector.Sel.Name {
	case "Sprintf", "Errorf", "Printf":
		return 0
	case "Fprintf":
		return 1
	}
	return -1
}

func isLogCall(function ast.Expr) bool {
	if named, ok := function.(*ast.Ident); ok {
		return named.Name == "logHook"
	}
	selector, ok := function.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	for receiver := selector.X; receiver != nil; {
		switch value := receiver.(type) {
		case *ast.Ident:
			return value.Name == "log" || value.Name == "logger" || value.Name == "logging"
		case *ast.SelectorExpr:
			if value.Sel.Name == "log" || value.Sel.Name == "logger" {
				return true
			}
			receiver = value.X
		default:
			return false
		}
	}
	return false
}

func textArgumentPositions(format string, argumentCount int) []int {
	positions := []int{}
	argumentIndex := 0
	for index := 0; index < len(format); index++ {
		if format[index] != '%' || index+1 == len(format) {
			continue
		}
		index++
		if format[index] == '%' {
			continue
		}
		for index < len(format) && strings.ContainsRune("-+# 0123456789.[]*", rune(format[index])) {
			if format[index] == '[' || format[index] == '*' {
				return allArguments(argumentCount)
			}
			index++
		}
		if index >= len(format) {
			break
		}
		if (format[index] == 's' || format[index] == 'v') && argumentIndex < argumentCount {
			positions = append(positions, argumentIndex)
		}
		if format[index] != '%' {
			argumentIndex++
		}
	}
	return positions
}

func allArguments(argumentCount int) []int {
	positions := make([]int, argumentCount)
	for index := range positions {
		positions[index] = index
	}
	return positions
}

func render(positions *token.FileSet, value ast.Node) string {
	var output strings.Builder
	_ = printer.Fprint(&output, positions, value)
	return output.String()
}
