package internal

import (
	"fmt"
	"go/ast"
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
const remainingImportDirectionExceptionCount = 0

// Each row lists the other internal package families this foundation may use.
var allowedInternalImports = map[string][]string{
	"financejobs":   {"budget", "config", "db", "decide", "finance", "llm", "models", "util"},
	"ingest":        {"computer", "db", "llm", "models", "sources", "storage", "util"},
	"journaljobs":   {"config", "db", "journal", "llm", "models", "place", "push", "util"},
	"memoryjobs":    {"calendar", "config", "db", "decide", "llm", "models", "recordlink", "util", "version"},
	"operatorjobs":  {"config", "db", "llm", "models", "storageusage", "util"},
	"recordingjobs": {"calendar", "config", "db", "llm", "models", "recording", "storage", "util"},
	"models":        {"util"},
	"db":            {"models", "util"},
	"config":        {"models", "util"},
	"storage":       {"util"},
	"llm":           {"config", "decide", "util"},
	"computer":      {"passwords", "picture", "sources", "util"},
	"util":          {},
}

type importDirection struct {
	sourcePackage string
	targetPackage string
}

// Remove an exception when its import moves to a caller or a shared package.
var importDirectionExceptions = map[importDirection]string{}

var databaseImportExceptions = map[string]string{
	"cmd/server":  "the server program starts and administers its database",
	"localserver": "the client console reads local settings for first-run sign-in, offline DKIM, and hook installation",
}

var databaseImportRoots = []string{"bootstrap", "configstore", "db"}

func TestImportDirections(test *testing.T) {
	if len(importDirectionExceptions) != remainingImportDirectionExceptionCount {
		test.Fatalf("update the exception count only when removing an import; see %s", importRulesDocument)
	}
	importFindings, observedImportExceptions, observedDatabaseExceptions, err := inspectImportDirections(".")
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
	for sourcePackage, reason := range databaseImportExceptions {
		if reason == "" {
			test.Errorf("internal/%s needs a database import exception reason; see %s", sourcePackage, importRulesDocument)
		}
		if !observedDatabaseExceptions[sourcePackage] {
			test.Errorf("remove unused database import exception for internal/%s; see %s", sourcePackage, importRulesDocument)
		}
	}
}

func TestAgentToolsUseNoConcreteClient(test *testing.T) {
	findings, err := inspectToolClientUse(filepath.Join("agent", "tools"))
	if err != nil {
		test.Fatal(err)
	}
	for _, finding := range findings {
		test.Error(finding)
	}
}

func TestAgentToolsRejectConcreteClient(test *testing.T) {
	toolsDirectory := test.TempDir()
	source := "package sample\nimport remote \"" + internalImportPrefix + "client\"\nvar _ *remote.Client\nfunc open() { remote.New() }\n"
	if err := os.WriteFile(filepath.Join(toolsDirectory, "forbidden.go"), []byte(source), 0o600); err != nil {
		test.Fatal(err)
	}
	findings, err := inspectToolClientUse(toolsDirectory)
	if err != nil {
		test.Fatal(err)
	}
	if len(findings) != 2 || !strings.Contains(strings.Join(findings, "\n"), "client.Client") ||
		!strings.Contains(strings.Join(findings, "\n"), "client.New") ||
		!strings.Contains(strings.Join(findings, "\n"), importRulesDocument) {
		test.Fatalf("concrete client use did not name its rule: %v", findings)
	}
	if err := os.WriteFile(filepath.Join(toolsDirectory, "dot.go"), []byte("package sample\nimport . \""+internalImportPrefix+"client\"\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	findings, err = inspectToolClientUse(toolsDirectory)
	if err != nil {
		test.Fatal(err)
	}
	if len(findings) != 3 || !strings.Contains(strings.Join(findings, "\n"), "may not dot-import internal/client") {
		test.Fatalf("dot import bypassed the concrete client rule: %v", findings)
	}
}

func inspectToolClientUse(toolsDirectory string) ([]string, error) {
	var findings []string
	fileSet := token.NewFileSet()
	err := filepath.WalkDir(toolsDirectory, func(filePath string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(filePath, ".go") || strings.HasSuffix(filePath, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fileSet, filePath, nil, 0)
		if err != nil {
			return err
		}
		var clientImportName string
		for _, imported := range file.Imports {
			importPath, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				return err
			}
			if importPath == internalImportPrefix+"client" {
				clientImportName = "client"
				if imported.Name != nil {
					clientImportName = imported.Name.Name
					if clientImportName == "." {
						findings = append(findings, fmt.Sprintf("%s: internal/agent/tools may not dot-import internal/client; see %s, step 4", fileSet.Position(imported.Pos()), importRulesDocument))
					}
				}
			}
		}
		if clientImportName == "" {
			return nil
		}
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			packageName, ok := selector.X.(*ast.Ident)
			if !ok || packageName.Name != clientImportName {
				return true
			}
			if selector.Sel.Name == "Client" || selector.Sel.Name == "New" {
				findings = append(findings, fmt.Sprintf("%s: internal/agent/tools may not use client.%s; see %s, step 4", fileSet.Position(selector.Pos()), selector.Sel.Name, importRulesDocument))
			}
			return true
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(findings)
	return findings, nil
}

func TestImportDirectionsRejectForbiddenImport(test *testing.T) {
	internalDirectory := test.TempDir()
	for _, sourcePackageRoot := range importSourceRoots() {
		if err := os.Mkdir(filepath.Join(internalDirectory, sourcePackageRoot), 0o700); err != nil {
			test.Fatal(err)
		}
	}
	modelsDirectory := filepath.Join(internalDirectory, "models")
	if err := os.WriteFile(filepath.Join(modelsDirectory, "forbidden.go"), []byte("package models\nimport \""+internalImportPrefix+"agent\"\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	importFindings, _, _, err := inspectImportDirections(internalDirectory)
	if err != nil {
		test.Fatal(err)
	}
	if len(importFindings) != 1 || !strings.Contains(importFindings[0], "internal/models may not import internal/agent") || !strings.Contains(importFindings[0], importRulesDocument) {
		test.Fatalf("forbidden import did not name its rule: %v", importFindings)
	}
}

func TestImportDirectionsRejectClientDatabaseImport(test *testing.T) {
	internalDirectory := test.TempDir()
	for _, sourcePackageRoot := range importSourceRoots() {
		if err := os.Mkdir(filepath.Join(internalDirectory, sourcePackageRoot), 0o700); err != nil {
			test.Fatal(err)
		}
	}
	clientDirectory := filepath.Join(internalDirectory, "cmd")
	if err := os.WriteFile(filepath.Join(clientDirectory, "forbidden.go"), []byte("package cmd\nimport \""+internalImportPrefix+"db\"\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	clientDirectory = filepath.Join(internalDirectory, "client")
	if err := os.WriteFile(filepath.Join(clientDirectory, "forbidden.go"), []byte("package client\nimport \""+internalImportPrefix+"configstore\"\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	importFindings, _, _, err := inspectImportDirections(internalDirectory)
	if err != nil {
		test.Fatal(err)
	}
	joinedFindings := strings.Join(importFindings, "\n")
	if len(importFindings) != 2 || !strings.Contains(joinedFindings, "internal/cmd may not import internal/db") ||
		!strings.Contains(joinedFindings, "internal/client may not import internal/configstore") ||
		!strings.Contains(joinedFindings, importRulesDocument) {
		test.Fatalf("forbidden client import did not name its rule: %v", importFindings)
	}
}

func importSourceRoots() []string {
	roots := []string{"cmd", "client", "localserver"}
	for sourcePackageRoot := range allowedInternalImports {
		roots = append(roots, sourcePackageRoot)
	}
	slices.Sort(roots)
	return roots
}

func inspectImportDirections(internalDirectory string) ([]string, map[importDirection]bool, map[string]bool, error) {
	var importFindings []string
	observedImportExceptions := make(map[importDirection]bool)
	observedDatabaseExceptions := make(map[string]bool)
	sourceFileSet := token.NewFileSet()
	for _, sourcePackageRoot := range importSourceRoots() {
		allowedTargetRoots, hasAllowList := allowedInternalImports[sourcePackageRoot]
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
				if sourcePackageRoot == targetPackageRoot {
					continue
				}
				if (sourcePackageRoot == "cmd" || sourcePackageRoot == "client" || sourcePackageRoot == "localserver") && slices.Contains(databaseImportRoots, targetPackageRoot) {
					if _, isException := databaseImportExceptions[sourcePackage]; isException {
						observedDatabaseExceptions[sourcePackage] = true
						continue
					}
					importFindings = append(importFindings, fmt.Sprintf("%s: internal/%s may not import internal/%s; see %s", sourceFileSet.Position(importSpec.Pos()), sourcePackage, targetPackage, importRulesDocument))
					continue
				}
				if !hasAllowList || slices.Contains(allowedTargetRoots, targetPackageRoot) {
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
			return nil, nil, nil, err
		}
	}
	slices.Sort(importFindings)
	return importFindings, observedImportExceptions, observedDatabaseExceptions, nil
}
