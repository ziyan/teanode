package internal

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const internalImportPrefix = "github.com/ziyan/teanode/internal/"
const importRulesDocument = "docs/planning/engineering-cleanup-execplan.md, Milestone 3"
const remainingImportDirectionExceptionCount = 6

// Each row lists the other internal package families this foundation may use.
var allowedInternalImports = map[string][]string{
	"models":   {"util"},
	"db":       {"models", "util"},
	"config":   {"models", "util"},
	"storage":  {"util"},
	"llm":      {"config", "decide", "util"},
	"computer": {"passwords", "picture", "sources", "util"},
	"util":     {},
}

type importDirection struct {
	sourcePackage string
	targetPackage string
}

// Remove an exception when its import moves to a caller or a shared package.
var importDirectionExceptions = map[importDirection]string{
	{"db", "agent/privateturn"}: "insight queries still classify private turns",
	{"db", "calendar"}:          "calendar sharing still redacts events in db",
	{"db", "finance"}:           "finance methods still use finance types and arithmetic",
	{"db", "health"}:            "health methods still use health types and validation",
	{"db", "version"}:           "revision and graph rows still record the server version",
	{"config", "db"}:            "configuration database persistence still lives in config",
}

func TestImportDirections(test *testing.T) {
	if len(importDirectionExceptions) != remainingImportDirectionExceptionCount {
		test.Fatalf("update the exception count only when removing an import; see %s", importRulesDocument)
	}
	importFindings, observedImportExceptions, err := inspectImportDirections(".")
	if err != nil {
		test.Fatal(err)
	}
	for _, importFinding := range importFindings {
		test.Error(importFinding)
	}
	for exceptionDirection, exceptionReason := range importDirectionExceptions {
		if exceptionReason == "" {
			test.Errorf("internal/%s -> internal/%s needs an exception reason; see %s", exceptionDirection.sourcePackage, exceptionDirection.targetPackage, importRulesDocument)
		}
		if !observedImportExceptions[exceptionDirection] {
			test.Errorf("remove unused exception internal/%s -> internal/%s; see %s", exceptionDirection.sourcePackage, exceptionDirection.targetPackage, importRulesDocument)
		}
	}
}

func TestImportDirectionsRejectForbiddenImport(test *testing.T) {
	internalDirectory := test.TempDir()
	for sourcePackageRoot := range allowedInternalImports {
		if err := os.Mkdir(filepath.Join(internalDirectory, sourcePackageRoot), 0o700); err != nil {
			test.Fatal(err)
		}
	}
	modelsDirectory := filepath.Join(internalDirectory, "models")
	if err := os.WriteFile(filepath.Join(modelsDirectory, "forbidden.go"), []byte("package models\nimport \""+internalImportPrefix+"agent\"\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	importFindings, _, err := inspectImportDirections(internalDirectory)
	if err != nil {
		test.Fatal(err)
	}
	if len(importFindings) != 1 || !strings.Contains(importFindings[0], "internal/models may not import internal/agent") || !strings.Contains(importFindings[0], importRulesDocument) {
		test.Fatalf("forbidden import did not name its rule: %v", importFindings)
	}
}

func inspectImportDirections(internalDirectory string) ([]string, map[importDirection]bool, error) {
	var importFindings []string
	observedImportExceptions := make(map[importDirection]bool)
	sourceFileSet := token.NewFileSet()
	for sourcePackageRoot, allowedTargetRoots := range allowedInternalImports {
		err := filepath.WalkDir(filepath.Join(internalDirectory, sourcePackageRoot), func(filePath string, directoryEntry fs.DirEntry, walkError error) error {
			if walkError != nil {
				return walkError
			}
			if directoryEntry.IsDir() {
				if directoryEntry.Name() == "testdata" || strings.HasPrefix(directoryEntry.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(filePath, ".go") || strings.HasSuffix(filePath, "_test.go") {
				return nil
			}
			parsedFile, err := parser.ParseFile(sourceFileSet, filePath, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			relativeDirectory, err := filepath.Rel(internalDirectory, filepath.Dir(filePath))
			if err != nil {
				return err
			}
			sourcePackage := filepath.ToSlash(relativeDirectory)
			for _, importSpec := range parsedFile.Imports {
				importPath, err := strconv.Unquote(importSpec.Path.Value)
				if err != nil {
					return err
				}
				if !strings.HasPrefix(importPath, internalImportPrefix) {
					continue
				}
				targetPackage := strings.TrimPrefix(importPath, internalImportPrefix)
				targetPackageRoot, _, _ := strings.Cut(targetPackage, "/")
				if sourcePackageRoot == targetPackageRoot || slices.Contains(allowedTargetRoots, targetPackageRoot) {
					continue
				}
				importedDirection := importDirection{sourcePackage: sourcePackage, targetPackage: targetPackage}
				if _, isException := importDirectionExceptions[importedDirection]; isException {
					observedImportExceptions[importedDirection] = true
					continue
				}
				importFindings = append(importFindings, fmt.Sprintf("%s: internal/%s may not import internal/%s; see %s", sourceFileSet.Position(importSpec.Pos()), sourcePackage, targetPackage, importRulesDocument))
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	slices.Sort(importFindings)
	return importFindings, observedImportExceptions, nil
}
