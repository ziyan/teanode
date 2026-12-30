//go:build ignore

// Run with go run scripts/audit-error-text.go [package patterns].
// It lists typed errors copied into text and counts untyped candidates.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/constant"
	"go/printer"
	"go/token"
	"go/types"
	"os"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

type finding struct {
	position   token.Position
	kind       string
	expression string
	call       string
}

func main() {
	checkClean := flag.Bool("check-clean", false, "fail when a package copies an error into text")
	flag.Parse()
	patterns := flag.Args()
	if len(patterns) == 0 {
		patterns = []string{"./internal/agent/...", "./internal/api/v1api/apigraph", "./internal/cmd/..."}
	}
	configuration := &packages.Config{Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo}
	loaded, err := packages.Load(configuration, patterns...)
	if err != nil || packages.PrintErrors(loaded) != 0 {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	errorType := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	var findings []finding
	exceptions := map[string]map[int]bool{}
	candidateCount := 0
	for _, pkg := range loaded {
		for _, file := range pkg.Syntax {
			for _, group := range file.Comments {
				for _, comment := range group.List {
					if !strings.HasPrefix(comment.Text, "// error-text-audit: ") || len(comment.Text) <= len("// error-text-audit: ") {
						continue
					}
					position := pkg.Fset.Position(comment.Pos())
					if exceptions[position.Filename] == nil {
						exceptions[position.Filename] = map[int]bool{}
					}
					exceptions[position.Filename][position.Line] = true
				}
			}
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				if isLogCall(call.Fun) || isPanicCall(call.Fun) {
					return false
				}
				if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "Error" && len(call.Args) == 0 {
					candidateCount++
					if implementsError(pkg.TypesInfo.TypeOf(selector.X), errorType) {
						findings = append(findings, finding{pkg.Fset.Position(call.Pos()), "Error()", render(pkg.Fset, selector.X), ""})
					}
				}
				foundFormat := false
				for index, argument := range call.Args {
					format, ok := constantString(pkg.TypesInfo, argument)
					if !ok {
						continue
					}
					positions := textArgumentPositions(format, len(call.Args)-index-1)
					if len(positions) == 0 {
						continue
					}
					foundFormat = true
					for _, position := range positions {
						value := call.Args[index+1+position]
						candidateCount++
						if implementsError(pkg.TypesInfo.TypeOf(value), errorType) {
							findings = append(findings, finding{pkg.Fset.Position(value.Pos()), "format", render(pkg.Fset, value), render(pkg.Fset, call.Fun)})
						}
					}
					break
				}
				if !foundFormat {
					if index := dynamicFormatIndex(call.Fun); index >= 0 && index < len(call.Args) {
						if _, isConstant := constantString(pkg.TypesInfo, call.Args[index]); !isConstant {
							for _, value := range call.Args[index+1:] {
								candidateCount++
								if implementsError(pkg.TypesInfo.TypeOf(value), errorType) {
									findings = append(findings, finding{pkg.Fset.Position(value.Pos()), "dynamic format", render(pkg.Fset, value), render(pkg.Fset, call.Fun)})
								}
							}
						}
					}
				}
				return true
			})
		}
	}
	sort.Slice(findings, func(first, second int) bool {
		left, right := findings[first], findings[second]
		if left.position.Filename != right.position.Filename {
			return left.position.Filename < right.position.Filename
		}
		if left.position.Offset != right.position.Offset {
			return left.position.Offset < right.position.Offset
		}
		return left.kind < right.kind
	})
	failed := false
	reportedCount := 0
	exceptionCount := 0
	for _, found := range findings {
		if exceptions[found.position.Filename][found.position.Line] {
			exceptionCount++
			continue
		}
		reportedCount++
		if *checkClean {
			failed = true
			fmt.Fprintf(os.Stderr, "%s: error becomes text without errorprefix.ForPerson: %s\n", found.position, found.expression)
			continue
		}
		fmt.Printf("%s %s %s", found.position, found.kind, found.expression)
		if found.call != "" {
			fmt.Printf(" in %s", found.call)
		}
		fmt.Println()
	}
	if *checkClean {
		if failed {
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "error text checked in %d packages\n", len(loaded))
		return
	}
	fmt.Fprintf(os.Stderr, "typed sites: %d; exceptions: %d; untyped candidates: %d\n", reportedCount, exceptionCount, candidateCount)
}

func implementsError(value types.Type, errorType *types.Interface) bool {
	return value != nil && types.Implements(value, errorType)
}

func constantString(information *types.Info, value ast.Expr) (string, bool) {
	typed, found := information.Types[value]
	if !found || typed.Value == nil || typed.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(typed.Value), true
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
	if selector.Sel.Name == "warn" {
		return true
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

func isPanicCall(function ast.Expr) bool {
	named, ok := function.(*ast.Ident)
	return ok && named.Name == "panic"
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
