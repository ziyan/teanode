package internal

import (
	"go/build"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectStructure(test *testing.T) {
	test.Parallel()

	const page = "docs/reference/project-structure.md"
	const root = ".."
	document, err := os.ReadFile(filepath.Join(root, page))
	if err != nil {
		test.Fatal(err)
	}
	rows := make(map[string]int)
	for index, line := range strings.Split(string(document), "\n") {
		if !strings.HasPrefix(line, "|") || line == "| Package | Purpose |" || line == "| --- | --- |" {
			continue
		}
		row, hasStart := strings.CutPrefix(line, "| `")
		row, hasEnd := strings.CutSuffix(row, " |")
		packagePath, purpose, found := strings.Cut(row, "` | ")
		if !hasStart || !hasEnd || !found || packagePath == "" || strings.TrimSpace(purpose) == "" {
			test.Errorf("%s:%d: expected | `package/path` | What the package does. |", page, index+1)
			continue
		}
		if previous := rows[packagePath]; previous != 0 {
			test.Errorf("%s:%d: %s already appears on line %d", page, index+1, packagePath, previous)
		}
		rows[packagePath] = index + 1
	}

	// Include test-only packages. MatchFile skips standalone scripts with a build tag.
	seen := make(map[string]bool)
	err = fs.WalkDir(os.DirFS(root), ".", func(filePath string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		name := entry.Name()
		if entry.IsDir() {
			if filePath != "." && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") ||
				name == "vendor" || name == "testdata" || name == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		packagePath := path.Dir(filePath)
		if seen[packagePath] || !strings.HasSuffix(name, ".go") {
			return nil
		}
		matches, err := build.Default.MatchFile(filepath.Join(root, packagePath), name)
		if err != nil || !matches {
			return err
		}
		seen[packagePath] = true
		if rows[packagePath] == 0 {
			test.Errorf("%s: add this line and supply the purpose:\n| `%s` | What the package does. |", page, packagePath)
		}
		delete(rows, packagePath)
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	for packagePath, line := range rows {
		test.Errorf("%s:%d: remove the row for %s, the package is gone", page, line, packagePath)
	}
}
