package sources

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestSourceErrorsKeepTheirDisplayText(t *testing.T) {
	for _, testCase := range []struct {
		content string
		want    string
	}{
		{"---\nname: Bad\ndescription: example\n---\n", `sources: Bad: the name "Bad" is not lowercase letters, digits and hyphens`},
		{"not a source type", "sources: the file does not begin with a --- header"},
	} {
		_, err := Parse([]byte(testCase.content))
		if err == nil || errorprefix.ForPerson(err) != testCase.want {
			t.Errorf("source error: got %v, want %q", err, testCase.want)
		}
	}
}

// Every type in the registry parses and passes the checks, so a type
// that is published is one TeaNode can install.
func TestTheRegistryTypesParse(t *testing.T) {
	paths, err := filepath.Glob("testdata/registry/*.md")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no registry types to read: %v", err)
	}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := Parse(content)
		if err != nil {
			t.Errorf("%s: %s", filepath.Base(path), err)
			continue
		}
		if parsed.Name+".md" != filepath.Base(path) {
			t.Errorf("%s is named %q", filepath.Base(path), parsed.Name)
		}
	}
}

// A time as seconds since 1970, for a search whose dates are whole days.
func TestTheEpochFilterGivesSeconds(t *testing.T) {
	parsed, err := compileTemplate("{{pass.at | epoch}}")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2024, 1, 31, 18, 50, 0, 0, time.UTC)
	rendered, err := parsed.render(Scope{Values: map[string]any{"pass": map[string]any{"at": at}}})
	if err != nil || rendered != "1706727000" {
		t.Fatalf("rendered %q, %v", rendered, err)
	}
}

// gone is keep or delete, and only on a listing whose containers are read.
func TestGoneIsKeepOrDelete(t *testing.T) {
	header := func(listing string) string {
		return "---\nname: printed\ndescription: records a command prints\ncontainers:\n" + listing + "records:\n  - command: [printf, '']\n    parse: jsonl\n    record: {id: \"{{item.id}}\", text: \"{{item.text}}\"}\n---\n"
	}
	listing := "  - command: [printf, '']\n    parse: jsonl\n    name: \"{{item.name}}\"\n"
	for _, gone := range []string{"keep", "delete"} {
		if _, err := Parse([]byte(header(listing + "    gone: " + gone + "\n"))); err != nil {
			t.Errorf("gone: %s was refused: %s", gone, err)
		}
	}
	if _, err := Parse([]byte(header(listing + "    gone: forever\n"))); err == nil || !strings.Contains(err.Error(), "gone is keep or delete") {
		t.Errorf("gone: forever was taken: %v", err)
	}
	parents := "  - id: folders\n    command: [printf, '']\n    parse: jsonl\n    only: parents\n    gone: keep\n"
	if _, err := Parse([]byte(header(parents + listing))); err == nil || !strings.Contains(err.Error(), "no records to keep") {
		t.Errorf("gone: keep on a listing of parents was taken: %v", err)
	}
}
