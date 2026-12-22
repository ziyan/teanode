package sources

import (
	"context"
	"os"
	"strings"
	"testing"
)

// confluenceSite is an invented site: two pages of spaces, and one space
// with a page, a blog post and a comment at each place one can stand.
func confluenceSite() map[string]string {
	search := func(kind string) string {
		expand := "version,history"
		if kind == "comment" {
			expand += ",extensions"
		}
		return "https://wiki.example.com/wiki/rest/api/content/search?limit=100&expand=" + expand + "&cql=type%20%3D%20" + kind + "%20and%20space%20%3D%20%22GARDEN%22"
	}
	item := func(id, title, more string) string {
		return `{"id": "` + id + `", "title": "` + title + `", "version": {"number": 3, "when": "2026-01-02T00:00:00.000Z", "by": {"displayName": "Gardener"}}, "history": {"createdDate": "2026-01-01T00:00:00.000Z"}, "_links": {"webui": "/x/` + id + `"}` + more + `}`
	}
	body := func(text string) string {
		return `{"body": {"storage": {"representation": "storage", "value": "<p>` + text + `</p>"}}}`
	}
	base := `"base": "https://wiki.example.com/wiki"`
	return map[string]string{
		"https://wiki.example.com/wiki/api/v2/spaces?limit=250":            `{"results": [{"id": "11", "key": "GARDEN", "name": "Garden"}], "_links": {"next": "/wiki/api/v2/spaces?limit=250&cursor=two", ` + base + `}}`,
		"https://wiki.example.com/wiki/api/v2/spaces?limit=250&cursor=two": `{"results": [{"id": "12", "key": "~gardener", "name": "Gardener"}], "_links": {` + base + `}}`,

		search("page"): `{"results": [` + item("1", "Roses", "") + `], "_links": {"next": "/rest/api/content/search?cursor=two", ` + base + `}}`,
		"https://wiki.example.com/wiki/rest/api/content/search?cursor=two": `{"results": [` + item("2", "Tulips", "") + `], "_links": {` + base + `}}`,
		search("blogpost"): `{"results": [` + item("3", "Spring", "") + `], "_links": {` + base + `}}`,
		search("comment"): `{"results": [` +
			item("4", "Re: Roses", `, "extensions": {"location": "footer"}`) + `,` +
			item("5", "Re: Roses", `, "extensions": {"location": "inline"}`) + `,` +
			item("6", "Re: plan.png", `, "extensions": {}`) + `], "_links": {` + base + `}}`,

		"https://wiki.example.com/wiki/api/v2/pages/1?body-format=storage":           body("Red"),
		"https://wiki.example.com/wiki/api/v2/pages/2?body-format=storage":           body("Yellow"),
		"https://wiki.example.com/wiki/api/v2/blogposts/3?body-format=storage":       body("Planting"),
		"https://wiki.example.com/wiki/api/v2/footer-comments/4?body-format=storage": body("Under"),
		"https://wiki.example.com/wiki/api/v2/inline-comments/5?body-format=storage": body("Inside"),
		"https://wiki.example.com/wiki/api/v2/footer-comments/6?body-format=storage": body("On a file"),
	}
}

func confluenceRunner(t *testing.T, executor Executor, state string) *Runner {
	t.Helper()
	content, err := os.ReadFile("testdata/registry/confluence-api.md")
	if err != nil {
		t.Fatal(err)
	}
	kind, err := Parse(content)
	if err != nil {
		t.Fatal(err)
	}
	kind.Pace = ""
	return &Runner{
		Type: kind, Executor: executor, State: state,
		Settings: map[string]any{"domain": "wiki.example.com", "email": "gardener@example.com"},
		Secrets:  map[string]string{"apiToken": "invented"},
	}
}

// Every space is listed to the last page and named by its key, and every
// page, post and comment keeps the identifier and version it is filed and
// kept under. A comment asked for at the wrong address is not found, which
// would leave it out and have the pass delete it.
func TestConfluenceReadsEveryKindUnderItsOwnName(t *testing.T) {
	executor := &fakeExecutor{requests: confluenceSite()}
	state := t.TempDir()
	runner := confluenceRunner(t, executor, state)
	containers, err := runner.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(containers) != 2 || containers[0].Name != "GARDEN.jsonl" || containers[1].Name != "~gardener.jsonl" {
		t.Fatalf("listed %v", containers)
	}
	records, err := runner.Read(context.Background(), containers[0])
	if err != nil {
		t.Fatalf("%v (asked %v)", err, executor.calls)
	}
	if found := strings.Join(ids(records), " "); found != "confluence:page:1 confluence:page:2 confluence:blogpost:3 confluence:comment:4 confluence:comment:5 confluence:comment:6" {
		t.Fatalf("read %s", found)
	}
	for index, want := range []string{"Roses\n\nRed", "Tulips\n\nYellow", "Spring\n\nPlanting", "Re: Roses\n\nUnder", "Re: Roses\n\nInside", "Re: plan.png\n\nOn a file"} {
		if records[index]["text"] != want || records[index]["author"] != "Gardener" || records[index]["channel"] != "Garden" {
			t.Errorf("record %d is %v", index, records[index])
		}
		name := cacheName("confluence-api", "GARDEN.jsonl", text(records[index]["id"]), "3")
		if _, err := os.Stat(state + "/detail/" + name + ".txt"); err != nil {
			t.Errorf("the body of %v is not kept under its version: %s", records[index]["id"], err)
		}
	}

	// The next pass lists again and asks for no body it has.
	executor.calls = nil
	if _, err := confluenceRunner(t, executor, state).Read(context.Background(), containers[0]); err != nil {
		t.Fatal(err)
	}
	for _, call := range executor.calls {
		if strings.Contains(call, "body-format") {
			t.Errorf("a kept body was asked for again: %s", call)
		}
	}
}

// goneExecutor answers what is under one address with 410.
type goneExecutor struct {
	*fakeExecutor
	gone string
}

func (self *goneExecutor) Request(ctx context.Context, request *PreparedRequest) (int, []byte, error) {
	if strings.Contains(request.URL, self.gone) {
		return 410, []byte("this deprecated endpoint has been removed"), nil
	}
	return self.fakeExecutor.Request(ctx, request)
}

// An endpoint the service removed fails the pass: read as nothing there, it
// would have the pass delete everything it did not see.
func TestARemovedConfluenceEndpointFailsThePass(t *testing.T) {
	for _, gone := range []string{"/api/v2/spaces", "cursor=two", "/content/search", "/pages/", "/inline-comments/"} {
		runner := confluenceRunner(t, &goneExecutor{&fakeExecutor{requests: confluenceSite()}, gone}, t.TempDir())
		containers, err := runner.List(context.Background())
		if err == nil {
			_, err = runner.Read(context.Background(), containers[0])
		}
		if err == nil || !strings.Contains(err.Error(), "410") {
			t.Errorf("with %s gone the pass said %v", gone, err)
		}
	}
}
