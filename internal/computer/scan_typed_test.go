package computer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/sources"
)

// A typed source is read end to end by running its type's commands here,
// through the records reader, and its state is kept under the person's
// cache rather than anywhere a request names.
func TestATypedSourceIsReadByRunningItsType(t *testing.T) {
	home := t.TempDir()
	kind := `---
name: printed
description: records a command prints
containers:
  - command: [printf, '{"name":"alpha"}\n{"name":"beta"}\n']
    parse: jsonl
    name: "{{item.name}}.jsonl"
    fields: {label: "{{item.name}}"}
records:
  - command: [printf, '{"id":"one","text":"hello from %s"}\n', "{{container.label}}"]
    parse: jsonl
    record: {id: "{{item.id}}", text: "{{item.text}}", kind: page, title: "{{container.label}} one"}
---
For people.
`
	arguments := &ScanArguments{
		Root: "/somewhere/else", Format: FormatTyped, SourceType: kind, SourceKey: "source01",
		Known: map[string]string{}, KnownID: "pass-1",
	}
	result, err := RunScan(context.Background(), &Options{Home: home}, arguments)
	if err != nil {
		t.Fatalf("RunScan: %s", err)
	}
	var found []string
	for _, entry := range result.Entries {
		found = append(found, entry.ExternalID+"="+entry.Text)
	}
	if strings.Join(found, ",") != "alpha.jsonl#one=hello from alpha,beta.jsonl#one=hello from beta" {
		t.Fatalf("the entries were %v", found)
	}
	if _, err := os.Stat(filepath.Join(home, ".cache", "teanode", "sources", "source01", "containers.json")); err != nil {
		t.Errorf("the listing is kept under the person's cache: %s", err)
	}
	if _, err := os.Stat("/somewhere/else"); err == nil {
		t.Errorf("the root the request named was used")
	}

	// A later page reads what the first page listed.
	arguments.After = "beta.jsonl"
	arguments.Known = nil
	result, err = RunScan(context.Background(), &Options{Home: home}, arguments)
	if err != nil || len(result.Entries) != 1 || result.Entries[0].ExternalID != "beta.jsonl#one" {
		t.Errorf("the second page: %+v, %v", result, err)
	}
}

// A type that needs a tool this computer lacks says so, rather than
// failing on whatever it ran first.
func TestATypedSourceSaysWhatToolIsMissing(t *testing.T) {
	kind := "---\nname: missing\ndescription: a tool nobody has\nrequires: [no-such-tool-anywhere]\ncontainers:\n  - {command: [no-such-tool-anywhere], parse: jsonl, name: x}\nrecords:\n  - {command: [no-such-tool-anywhere], parse: jsonl, record: {id: \"{{item.id}}\"}}\n---\n"
	_, err := RunScan(context.Background(), &Options{Home: t.TempDir()}, &ScanArguments{
		Format: FormatTyped, SourceType: kind, SourceKey: "source02", Known: map[string]string{}, KnownID: "pass-1",
	})
	if err == nil || !strings.Contains(err.Error(), "no-such-tool-anywhere, which is not installed") {
		t.Errorf("the error was %v", err)
	}
}

// What a source's directory learned under one set of settings is
// forgotten under another, and kept while they stay the same.
func TestATypedSourceForgetsWhatOtherSettingsLearned(t *testing.T) {
	root := t.TempDir()
	write := func() {
		for _, name := range []string{"containers.json", "since.json", "store/one.jsonl", "files/kept/file.txt"} {
			path := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(root, name))
		return err == nil
	}
	write()
	if err := forgetOtherSettings(root, "name: invented-mail", map[string]any{"account": "someone@example.com"}); err != nil {
		t.Fatal(err)
	}
	if !exists("containers.json") || !exists("store/one.jsonl") {
		t.Fatalf("a directory from before settings were written down was cleared")
	}
	if err := forgetOtherSettings(root, "name: invented-mail", map[string]any{"account": "someone@example.com"}); err != nil {
		t.Fatal(err)
	}
	if !exists("since.json") {
		t.Fatalf("the same settings cleared the directory")
	}
	if err := forgetOtherSettings(root, "name: invented-mail", map[string]any{"account": "another@example.com"}); err != nil {
		t.Fatal(err)
	}
	if exists("containers.json") || exists("since.json") || exists("store") {
		t.Fatalf("other settings kept what the first ones learned")
	}
	if !exists("files/kept/file.txt") {
		t.Fatalf("fetched files were thrown away")
	}
}

// A type's request follows a redirect only on its own host, so the
// credential it carries never reaches another, and a failure does not
// repeat the address, which may say more than the host.
func TestATypedRequestKeepsItsCredentialOnItsHost(t *testing.T) {
	reached := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		reached = request.Header.Get("X-Api-Key") != ""
	}))
	defer elsewhere.Close()
	here := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, elsewhere.URL+"/steal", http.StatusFound)
	}))
	defer here.Close()
	// Two test servers share 127.0.0.1 and differ by port, which is a
	// different host all the same.
	_, _, err := DoRequest(context.Background(), &sources.PreparedRequest{Method: "GET", URL: here.URL + "/items?page=secret-looking", Headers: map[string]string{"X-Api-Key": "the-key"}})
	if err == nil || reached {
		t.Fatalf("the redirect was followed with the key: %v, reached %v", err, reached)
	}
	if strings.Contains(err.Error(), "secret-looking") {
		t.Fatalf("the failure repeats the address: %s", err)
	}
}

// A type that takes longer than a page's clock to read its container still
// sends what it read in one page, rather than one entry and then out of
// time: the reading had a deadline of its own.
func TestATypedContainerSlowerThanThePageClockIsSentWhole(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the command here is sh")
	}
	was := scanPageTime
	scanPageTime = 300 * time.Millisecond
	t.Cleanup(func() { scanPageTime = was })
	kind := `---
name: slow
description: a container slower to read than a page's clock
containers:
  - {fixed: [{}], name: threads.jsonl}
records:
  - command: [sh, -c, 'sleep 0.6; for i in 1 2 3 4 5 6; do printf "{\"id\":\"t%s\",\"text\":\"thread %s\"}\n" $i $i; done']
    parse: jsonl
    record: {id: "{{item.id}}", text: "{{item.text}}", kind: page}
---
`
	result, err := RunScan(context.Background(), &Options{Home: t.TempDir()}, &ScanArguments{
		Format: FormatTyped, SourceType: kind, SourceKey: "source03", Known: map[string]string{}, KnownID: "pass-1",
	})
	if err != nil {
		t.Fatalf("RunScan: %s", err)
	}
	if len(result.Entries) != 6 || result.Next != "" {
		t.Fatalf("the container is one page of six: %d entries, next %q", len(result.Entries), result.Next)
	}
}

// The pages after the first of a pass answer a container the pass has read
// from what was kept, rather than reading it again: a mailbox read a month
// at a time spent every page reading the next months and sent nothing new.
// A new pass reads again.
func TestLaterPagesOfAPassAnswerFromWhatWasKept(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the command here is sh")
	}
	home := t.TempDir()
	calls := filepath.Join(home, "calls")
	kind := `---
name: counted
description: a container that keeps what it read
containers:
  - {fixed: [{}], name: threads.jsonl}
records:
  - command: [sh, -c, 'echo x >> ` + calls + `; for i in 1 2 3; do printf "{\"id\":\"t%s\",\"text\":\"thread %s\"}\n" $i $i; done']
    parse: jsonl
    since: {first: "2026-01-01T00:00:00Z"}
    record: {id: "{{item.id}}", text: "{{item.text}}", kind: page}
---
`
	scan := func(after, pass string) *ScanResult {
		t.Helper()
		result, err := RunScan(context.Background(), &Options{Home: home}, &ScanArguments{
			Format: FormatTyped, SourceType: kind, SourceKey: "source04", After: after, Most: 1,
			Known: map[string]string{}, KnownID: pass,
		})
		if err != nil {
			t.Fatalf("RunScan: %s", err)
		}
		return result
	}
	counted := func() int {
		content, _ := os.ReadFile(calls)
		return strings.Count(string(content), "x")
	}

	first := scan("", "pass-1")
	if len(first.Entries) != 1 || first.Next == "" || counted() != 1 {
		t.Fatalf("the first page reads and sends one: %d entries, next %q, %d calls", len(first.Entries), first.Next, counted())
	}
	// The program started again, and what this one read is no longer
	// held in memory.
	func() {
		recordsCache.mutex.Lock()
		defer recordsCache.mutex.Unlock()
		recordsCache.files = nil
	}()
	second := scan(first.Next, "pass-1")
	if len(second.Entries) != 1 || counted() != 1 {
		t.Fatalf("a later page answers from what was kept: %d entries, %d calls", len(second.Entries), counted())
	}
	scan("", "pass-2")
	if counted() != 2 {
		t.Fatalf("a new pass reads again: %d calls", counted())
	}
}

// A listing that says gone: keep marks its containers' entries kept when
// gone, and the page that lists says which of its containers it listed;
// a listing that does not say so marks nothing, and the pages after the
// first list nothing.
func TestATypedSourceSaysWhichContainersOutliveTheirFiles(t *testing.T) {
	home := t.TempDir()
	kind := `---
name: printed
description: records a command prints
containers:
  - command: [printf, '{"name":"notes"}\n']
    parse: jsonl
    name: "{{item.name}}.md"
    fields: {label: "{{item.name}}"}
  - command: [printf, '{"name":"alpha"}\n{"name":"beta"}\n']
    parse: jsonl
    name: "{{item.name}}.jsonl"
    fields: {label: "{{item.name}}"}
    gone: keep
records:
  - command: [printf, '{"id":"one","text":"hello from %s"}\n', "{{container.label}}"]
    parse: jsonl
    record: {id: "{{item.id}}", text: "{{item.text}}", kind: chat, title: "{{container.label}} one"}
---
For people.
`
	arguments := &ScanArguments{
		Root: "/somewhere/else", Format: FormatTyped, SourceType: kind, SourceKey: "source01",
		Known: map[string]string{}, KnownID: "pass-1",
	}
	result, err := RunScan(context.Background(), &Options{Home: home}, arguments)
	if err != nil {
		t.Fatalf("RunScan: %s", err)
	}
	if strings.Join(result.KeptContainers, ",") != "alpha.jsonl,beta.jsonl" {
		t.Errorf("the first page said it listed %v", result.KeptContainers)
	}
	var marked []string
	for _, entry := range result.Entries {
		if entry.IsKeptWhenGone {
			marked = append(marked, entry.ExternalID)
		}
	}
	if strings.Join(marked, ",") != "alpha.jsonl#one,beta.jsonl#one" {
		t.Errorf("the entries kept when gone were %v", marked)
	}

	arguments.After = "beta.jsonl"
	arguments.Known = nil
	result, err = RunScan(context.Background(), &Options{Home: home}, arguments)
	if err != nil || len(result.KeptContainers) != 0 {
		t.Fatalf("the second page: %+v, %v", result, err)
	}
	marked = nil
	for _, entry := range result.Entries {
		marked = append(marked, entry.ExternalID+"="+strconv.FormatBool(entry.IsKeptWhenGone))
	}
	if strings.Join(marked, ",") != "beta.jsonl#one=true,notes.md#one=false" {
		t.Errorf("the second page's entries were %v", marked)
	}
}
