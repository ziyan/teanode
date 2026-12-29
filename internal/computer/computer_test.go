package computer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeConnection is the server's side: what it sends the program, and what
// the program answered.
type fakeConnection struct {
	incoming chan message
	outgoing chan message
}

func (self *fakeConnection) ReadJSON(value any) error {
	received, ok := <-self.incoming
	if !ok {
		return context.Canceled
	}
	encoded, _ := json.Marshal(received)
	return json.Unmarshal(encoded, value)
}

func (self *fakeConnection) WriteJSON(value any) error {
	encoded, _ := json.Marshal(value)
	var sent message
	_ = json.Unmarshal(encoded, &sent)
	self.outgoing <- sent
	return nil
}

func (self *fakeConnection) next(t *testing.T, kind string) message {
	t.Helper()
	for {
		select {
		case sent := <-self.outgoing:
			if sent.Type == kind {
				return sent
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no %s came", kind)
		}
	}
}

func TestServeAnswersTheAgentInsideWhatWasAllowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the shell here is sh")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("first\nsecond\nthird\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	connection := &fakeConnection{incoming: make(chan message, 8), outgoing: make(chan message, 8)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, connection, &Options{Token: "t", Name: "laptop", Home: root}) }()

	hello := connection.next(t, "hello")
	if hello.Protocol != Protocol || hello.Token != "t" || hello.Name != "laptop" || hello.System == "" || hello.Home != root {
		t.Fatalf("hello %+v", hello)
	}
	// Without background commands of its own that outlive the
	// connection, the program does not offer them.
	if slices.Contains(hello.Features, FeatureBackground) {
		t.Fatalf("background commands offered by a program that would kill them with the connection: %+v", hello.Features)
	}
	connection.incoming <- message{Type: "welcome", Protocol: Protocol}

	ask := func(id int64, action string, args any) message {
		encoded, _ := json.Marshal(args)
		connection.incoming <- message{Type: "act", ID: id, Action: action, Args: encoded}
		for {
			answer := connection.next(t, "result")
			if answer.ID == id {
				return answer
			}
		}
	}
	answer := ask(1, "shell", ShellArguments{Command: "echo hi; echo oops >&2; exit 3"})
	var ran ShellResult
	_ = json.Unmarshal(answer.Data, &ran)
	if !answer.OK || ran.Stdout != "hi\n" || ran.Stderr != "oops\n" || ran.ExitCode != 3 {
		t.Fatalf("shell %+v %+v", answer, ran)
	}
	if answer := ask(2, "shell", ShellArguments{Command: "   "}); answer.OK || !strings.Contains(answer.Error, "no command") {
		t.Fatalf("an empty command is said: %+v", answer)
	}
	if answer := ask(3, "shell", ShellArguments{Command: "sleep 5", Timeout: 1}); !answer.OK || !strings.Contains(string(answer.Data), `"timedOut":true`) {
		t.Fatalf("a long command is stopped: %+v", answer)
	}
	answer = ask(4, "filesystem", FilesystemArguments{Action: "list", Path: "."})
	if !answer.OK || !strings.Contains(string(answer.Data), `"name":"notes.txt"`) {
		t.Fatalf("list %+v", answer)
	}
	answer = ask(5, "filesystem", FilesystemArguments{Action: "read", Path: "~/notes.txt", Offset: 1, Limit: 1})
	if !answer.OK || !strings.Contains(string(answer.Data), `"content":"second"`) || !strings.Contains(string(answer.Data), `"more":true`) {
		t.Fatalf("read %+v", answer)
	}
	if answer := ask(6, "filesystem", FilesystemArguments{Action: "info", Path: "/"}); !answer.OK || !strings.Contains(string(answer.Data), `"kind":"directory"`) {
		t.Fatalf("anywhere on the machine, as the person: %+v", answer)
	}
	if answer := ask(7, "filesystem", FilesystemArguments{Action: "write", Path: "made/later.txt", Content: "x"}); !answer.OK {
		t.Fatalf("a write makes the directories on the way: %+v", answer)
	}
	if answer := ask(8, "filesystem", FilesystemArguments{Action: "append", Path: "made/later.txt", Content: "yz\n"}); !answer.OK {
		t.Fatalf("append %+v", answer)
	}
	if answer := ask(9, "filesystem", FilesystemArguments{Action: "edit", Path: "made/later.txt", Find: "xyz", Replace: "abc"}); !answer.OK || !strings.Contains(string(answer.Data), `"replaced":1`) {
		t.Fatalf("edit %+v", answer)
	}
	if answer := ask(17, "filesystem", FilesystemArguments{Action: "edit", Path: "notes.txt", Find: "nowhere"}); answer.OK || !strings.Contains(answer.Error, "does not contain") {
		t.Fatalf("an edit of text that is not there changes nothing: %+v", answer)
	}
	if answer := ask(18, "filesystem", FilesystemArguments{Action: "edit", Path: "notes.txt", Find: "d", Replace: "D"}); answer.OK || !strings.Contains(answer.Error, "times") {
		t.Fatalf("an ambiguous edit changes nothing: %+v", answer)
	}
	if answer := ask(19, "filesystem", FilesystemArguments{Action: "edit", Path: "notes.txt", Find: "d", Replace: "D", All: true}); !answer.OK || !strings.Contains(string(answer.Data), `"replaced":2`) {
		t.Fatalf("all replaces every one: %+v", answer)
	}
	if answer := ask(20, "filesystem", FilesystemArguments{Action: "copy", Path: "made/later.txt", Destination: "copies/later.txt"}); !answer.OK {
		t.Fatalf("copy %+v", answer)
	}
	if content, err := os.ReadFile(filepath.Join(root, "copies", "later.txt")); err != nil || string(content) != "abc\n" {
		t.Fatalf("the copy carries the edited content: %q %v", content, err)
	}
	if answer := ask(10, "filesystem", FilesystemArguments{Action: "search", Path: ".", Pattern: "*.txt"}); !answer.OK || !strings.Contains(string(answer.Data), "later.txt") || !strings.Contains(string(answer.Data), "notes.txt") {
		t.Fatalf("search %+v", answer)
	}
	if answer := ask(15, "filesystem", FilesystemArguments{Action: "grep", Path: ".", Pattern: "sec.n[dD]|^abc$"}); !answer.OK || !strings.Contains(string(answer.Data), `"line":2,"text":"seconD"`) || !strings.Contains(string(answer.Data), "later.txt") {
		t.Fatalf("grep %+v", answer)
	}
	if answer := ask(16, "filesystem", FilesystemArguments{Action: "grep", Path: "notes.txt", Pattern: "("}); answer.OK || !strings.Contains(answer.Error, "regular expression") {
		t.Fatalf("a bad pattern is said: %+v", answer)
	}
	if answer := ask(11, "filesystem", FilesystemArguments{Action: "move", Path: "made/later.txt", Destination: "moved.txt"}); !answer.OK {
		t.Fatalf("move %+v", answer)
	}
	if answer := ask(13, "filesystem", FilesystemArguments{Action: "delete", Path: "moved.txt"}); !answer.OK {
		t.Fatalf("delete %+v", answer)
	}
	if answer := ask(14, "burn", nil); answer.OK || !strings.Contains(answer.Error, "not something") {
		t.Fatalf("an unknown action: %+v", answer)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled context ends the service")
	}
}

func TestServeStopsWhenRefused(t *testing.T) {
	connection := &fakeConnection{incoming: make(chan message, 2), outgoing: make(chan message, 2)}
	done := make(chan error, 1)
	go func() { done <- Serve(context.Background(), connection, &Options{Token: "bad", Home: t.TempDir()}) }()
	connection.next(t, "hello")
	connection.incoming <- message{Type: "refused", Reason: "the token is not one this server takes"}
	err := <-done
	var refused *RefusedError
	if !errorAs(err, &refused) || !strings.Contains(err.Error(), "not one this server takes") {
		t.Fatalf("refused: %v", err)
	}
}

func errorAs(err error, target **RefusedError) bool {
	refused, ok := err.(*RefusedError)
	if ok {
		*target = refused
	}
	return ok
}

// fetch hands a file across whole, as base64 with its type; a directory
// and a file too large are refused.
func TestFilesystemFetchesAFileWhole(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "cat.png"), []byte{0x89, 'P', 'N', 'G', 1, 2, 3}, 0o644); err != nil {
		t.Fatalf("WriteFile: %s", err)
	}
	answer, err := RunFilesystem(&Options{Home: home}, &FilesystemArguments{Action: "fetch", Path: "~/cat.png"})
	if err != nil {
		t.Fatalf("fetch: %s", err)
	}
	fields := answer.(map[string]any)
	if fields["name"] != "cat.png" || fields["content_type"] != "image/png" || fields["bytes"] != 7 || fields["base64"] != base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G', 1, 2, 3}) {
		t.Fatalf("the file, whole: %v", fields)
	}
	if _, err := RunFilesystem(&Options{Home: home}, &FilesystemArguments{Action: "fetch", Path: "~"}); err == nil {
		t.Fatal("a directory is refused")
	}
}

// put is the other direction: a file the server holds, written onto the
// machine whole, bytes and all. It is what makes a document the agent
// cannot read useful — the person's own programs can open it.
func TestFilesystemPutsAFileWhole(t *testing.T) {
	home := t.TempDir()
	content := []byte{'%', 'P', 'D', 'F', '-', 1, 2, 0}
	answer, err := RunFilesystem(&Options{Home: home}, &FilesystemArguments{
		Action: "put", Path: "~/papers/plan.pdf", Base64: base64.StdEncoding.EncodeToString(content),
	})
	if err != nil {
		t.Fatalf("put: %s", err)
	}
	fields := answer.(map[string]any)
	if fields["name"] != "plan.pdf" || fields["bytes"] != len(content) {
		t.Fatalf("what was written: %v", fields)
	}
	// The directories on the way are made, as write makes them, and the
	// bytes are the bytes: a PDF that lost a byte is not a PDF.
	written, err := os.ReadFile(filepath.Join(home, "papers", "plan.pdf"))
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	if !bytes.Equal(written, content) {
		t.Fatalf("the file is %v, want %v", written, content)
	}
	if _, err := RunFilesystem(&Options{Home: home}, &FilesystemArguments{Action: "put", Path: "~", Base64: "AAAA"}); err == nil {
		t.Fatal("a directory is refused")
	}
	if _, err := RunFilesystem(&Options{Home: home}, &FilesystemArguments{Action: "put", Path: "~/x", Base64: "not base64!"}); err == nil {
		t.Fatal("content that is not base64 is refused")
	}
}

// A request belongs to the connection that asked it: when the connection
// ends, what it started is stopped rather than left running for an answer
// nobody will read.
func TestARequestEndsWithItsConnection(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the shell here is sh")
	}
	root := t.TempDir()
	connection := &fakeConnection{incoming: make(chan message, 8), outgoing: make(chan message, 8)}
	done := make(chan error, 1)
	go func() {
		done <- Serve(context.Background(), connection, &Options{Token: "t", Name: "laptop", Home: root})
	}()
	connection.next(t, "hello")
	connection.incoming <- message{Type: "welcome", Protocol: Protocol}

	started := filepath.Join(root, "started")
	marker := filepath.Join(root, "finished")
	encoded, _ := json.Marshal(ShellArguments{Command: "touch " + started + " && sleep 3 && touch " + marker, Timeout: 60})
	connection.incoming <- message{Type: "act", ID: 1, Action: "shell", Args: encoded}
	waitForFile(t, started)
	close(connection.incoming)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("Serve did not return when the connection ended")
	}
	if answer := connection.next(t, "result"); answer.OK || answer.ID != 1 {
		t.Fatalf("the request was not canceled: %+v", answer)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("the request went on after its connection ended")
	}
}

// A connection that goes silent, with the program's pings leaving and
// nothing arriving, is dropped so the program connects again.
func TestASilentConnectionIsDropped(t *testing.T) {
	before, beforeSilent := pingEvery, silentMost
	pingEvery, silentMost = 20*time.Millisecond, 60*time.Millisecond
	defer func() { pingEvery, silentMost = before, beforeSilent }()
	connection := &fakeConnection{incoming: make(chan message, 8), outgoing: make(chan message, 64)}
	ended := make(chan error, 1)
	go func() {
		ended <- Serve(context.Background(), connection, &Options{Token: "t", Name: "laptop", Home: t.TempDir()})
	}()
	connection.next(t, "hello")
	connection.incoming <- message{Type: "welcome"}
	go func() {
		for range connection.outgoing {
		}
	}()
	select {
	case err := <-ended:
		if err == nil || !strings.Contains(err.Error(), "nothing came from the server") {
			t.Errorf("%v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a silent connection was kept")
	}
}

// A listing, a search and a grep give a page and say how to read on, with the
// count left; a long matching line is cut only past the line bound, and says
// how long it was.
func TestListSearchAndGrepPageWithOffset(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.log"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("alpha\nbeta alpha\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	long := strings.Repeat("alpha ", 1000)
	if err := os.WriteFile(filepath.Join(home, "wide.txt"), []byte(long+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	read := func(arguments *FilesystemArguments) map[string]any {
		t.Helper()
		answer, err := RunFilesystem(&Options{Home: home}, arguments)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(answer)
		var fields map[string]any
		if err := json.Unmarshal(encoded, &fields); err != nil {
			t.Fatal(err)
		}
		return fields
	}

	page := read(&FilesystemArguments{Action: "list", Path: "~", Limit: 4})
	if page["more"] != true || page["leftCount"] != float64(2) || page["nextOffset"] != float64(4) || len(page["entries"].([]any)) != 4 {
		t.Fatalf("a first page of a listing: %+v", page)
	}
	page = read(&FilesystemArguments{Action: "list", Path: "~", Limit: 4, Offset: 4})
	if page["more"] != false || page["leftCount"] != float64(0) || len(page["entries"].([]any)) != 2 || page["nextOffset"] != nil {
		t.Fatalf("the last page of a listing: %+v", page)
	}

	page = read(&FilesystemArguments{Action: "search", Path: "~", Pattern: "*.txt", Limit: 2})
	if page["leftCount"] != float64(3) || page["nextOffset"] != float64(2) {
		t.Fatalf("a first page of a search: %+v", page)
	}
	page = read(&FilesystemArguments{Action: "search", Path: "~", Pattern: "*.txt", Limit: 2, Offset: 4})
	if page["leftCount"] != float64(0) || len(page["entries"].([]any)) != 1 {
		t.Fatalf("the last page of a search: %+v", page)
	}

	page = read(&FilesystemArguments{Action: "grep", Path: "~", Pattern: "alpha", Limit: 5})
	if page["leftCount"] != float64(6) || page["nextOffset"] != float64(5) {
		t.Fatalf("a first page of a grep: %+v", page)
	}
	page = read(&FilesystemArguments{Action: "grep", Path: "~", Pattern: "alpha", Limit: 5, Offset: 10})
	matches := page["matches"].([]any)
	if page["leftCount"] != float64(0) || len(matches) != 1 {
		t.Fatalf("the last page of a grep: %+v", page)
	}
	cut := matches[len(matches)-1].(map[string]any)
	if cut["lineBytes"] != float64(len(long)) || len(cut["text"].(string)) != grepLineBytes {
		t.Fatalf("a long line says it was cut and how long it was: %+v", cut)
	}
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("never saw %s", path)
		}
	}
}
