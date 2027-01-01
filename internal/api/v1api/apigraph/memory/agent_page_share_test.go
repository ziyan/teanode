package memory_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

type pageShareWorld struct {
	*graphtest.PageShareWorld
	database db.Database
}

func newPageShareWorld(t *testing.T) *pageShareWorld {
	t.Helper()
	server := graphtest.NewServer(t)
	component, err := apigraph.New(server.Database, server.Config, server.Files, nil, nil, nil, nil, server.Authenticator, nil, &api.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	router := mux.NewRouter()
	if err := component.AddRoutes(router); err != nil {
		t.Fatal(err)
	}
	client := graphtest.Client{Handler: router}
	ask := func(t *testing.T, user *models.User, query string) (map[string]any, []string) {
		return client.CallWith(t, user, query, nil)
	}
	return &pageShareWorld{PageShareWorld: graphtest.NewPageShareWorld(t, server.Database, ask), database: server.Database}
}

func (self *pageShareWorld) share(t *testing.T, path string, grantee *models.User, isQuoteShared bool) string {
	t.Helper()
	data := self.Call(t, self.Ada, fmt.Sprintf(`mutation { ShareAgentPage(path: %q, granteeUserId: %q, isQuoteShared: %v) { id path granteeUsername isQuoteShared } }`,
		path, grantee.ID, isQuoteShared))
	return data["ShareAgentPage"].(map[string]any)["id"].(string)
}

func (self *pageShareWorld) read(user *models.User, ownerId, path string, t *testing.T) (map[string]any, []string) {
	t.Helper()
	return self.Ask(t, user, fmt.Sprintf(`query { ReadSharedAgentPage(ownerUserId: %q, path: %q) {
		ownerUsername ownerName path name opening isQuoteShared
		facts { number text evidenceSource evidenceQuote }
		edges { fromPath toPath }
		children { path }
	} }`, ownerId, path))
}

// A page that is not shared with the caller is not found, and so is a page
// beside one that is, and a page under one is found.
func TestASharedPageIsFoundOnlyWhereItIsShared(t *testing.T) {
	t.Parallel()
	world := newPageShareWorld(t)
	world.share(t, "people/a", world.Ben, false)

	for path, want := range map[string]bool{
		"people/a": true, "people/a/doctor": true,
		"people/ab": false, "projects/private": false, "people": false, "people/a/nobody": false,
	} {
		data, failures := world.read(world.Ben, world.Ada.ID, path, t)
		if got := len(failures) == 0; got != want {
			t.Errorf("ben reads %q: %v (%v), want %v", path, got, failures, want)
		}
		if !want && len(failures) > 0 && !strings.Contains(strings.ToLower(failures[0]), "not found") {
			t.Errorf("a refusal says not found, not why: %v", failures)
		}
		if want {
			page := data["ReadSharedAgentPage"].(map[string]any)
			if page["ownerUsername"] != world.Ada.Username {
				t.Errorf("the owner is named: %v", page)
			}
		}
	}

	// And not by anybody it is not shared with.
	for _, other := range []*models.User{world.Cora, world.Eve} {
		if _, failures := world.read(other, world.Ada.ID, "people/a", t); len(failures) == 0 {
			t.Errorf("%s reads a page not shared with them", other.Username)
		}
		listed, _ := world.Ask(t, other, `query { ListSharedAgentPages { path } }`)
		if rows, _ := listed["ListSharedAgentPages"].([]any); len(rows) != 0 {
			t.Errorf("%s is shown shared pages: %v", other.Username, rows)
		}
	}
	// The owner reads their own through their own operations, not this one.
	if _, failures := world.read(world.Ada, world.Ada.ID, "people/a", t); len(failures) == 0 {
		t.Error("the owner is not a reader of their own share")
	}
}

// The quotes are left out of what a reader is shown unless the owner shared
// them, and the source is the owner's.
func TestTheReaderSeesNoQuoteUnlessItIsShared(t *testing.T) {
	t.Parallel()
	world := newPageShareWorld(t)
	world.share(t, "people/a", world.Ben, false)
	data, _ := world.read(world.Ben, world.Ada.ID, "people/a", t)
	fact := data["ReadSharedAgentPage"].(map[string]any)["facts"].([]any)[0].(map[string]any)
	if fact["evidenceQuote"] != "" || fact["evidenceSource"] != "from Page-ada's mail" {
		t.Errorf("no quote, and the source as the owner's: %v", fact)
	}
	if strings.Contains(fmt.Sprint(data), "private mail") || strings.Contains(fmt.Sprint(data), "a-private-message") {
		t.Errorf("the mail leaks: %v", data)
	}
	world.share(t, "people/a", world.Ben, true)
	data, _ = world.read(world.Ben, world.Ada.ID, "people/a", t)
	fact = data["ReadSharedAgentPage"].(map[string]any)["facts"].([]any)[0].(map[string]any)
	if fact["evidenceQuote"] != "words from a private mail" {
		t.Errorf("the quote once it is shared: %v", fact)
	}
}

// Who may share, list and take back: the owner of a page, with a person they
// share a circle with, and nobody else.
func TestOnlyTheOwnerSharesAndTakesBack(t *testing.T) {
	t.Parallel()
	world := newPageShareWorld(t)
	shareId := world.share(t, "people/a", world.Ben, false)

	// Not with someone in no circle in common, nor in a circle the owner is
	// not in, nor for a page the owner does not have: not found.
	for _, query := range []string{
		fmt.Sprintf(`mutation { ShareAgentPage(path: "people/a", granteeUserId: %q) { id } }`, world.Cora.ID),
		fmt.Sprintf(`mutation { ShareAgentPage(path: "people/nobody", granteeUserId: %q) { id } }`, world.Ben.ID),
		`mutation { ShareAgentPage(path: "people/a", granteeUserId: "nobody-has-this-id") { id } }`,
		`mutation { ShareAgentPage(path: "people/a", granteeCircleId: "nobody-has-this-id") { id } }`,
	} {
		if said := world.Refused(t, world.Ada, query); !strings.Contains(strings.ToLower(said), "not found") {
			t.Errorf("a refusal says not found: %q for %s", said, query)
		}
	}
	// Neither a person and a circle at once nor nobody.
	world.Refused(t, world.Ada, fmt.Sprintf(`mutation { ShareAgentPage(path: "people/a", granteeUserId: %q, granteeCircleId: %q) { id } }`, world.Ben.ID, world.Home))
	world.Refused(t, world.Ada, `mutation { ShareAgentPage(path: "people/a") { id } }`)

	// Ben cannot share ada's page, list her shares, or take hers back.
	world.Refused(t, world.Ben, fmt.Sprintf(`mutation { UnshareAgentPage(shareId: %q) }`, shareId))
	listed := world.Call(t, world.Ben, `query { ListAgentPageShares { id } }`)
	if rows := listed["ListAgentPageShares"].([]any); len(rows) != 0 {
		t.Errorf("ben sees ada's shares: %v", rows)
	}
	// Someone who cannot use circles cannot share at all.
	world.Refused(t, world.Eve, fmt.Sprintf(`mutation { ShareAgentPage(path: "people/a", granteeUserId: %q) { id } }`, world.Ben.ID))

	listed = world.Call(t, world.Ada, `query { ListAgentPageShares { id path pageName granteeUsername isQuoteShared } }`)
	rows := listed["ListAgentPageShares"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["granteeUsername"] != world.Ben.Username || rows[0].(map[string]any)["path"] != "people/a" {
		t.Fatalf("ada's share: %v", rows)
	}

	// Ben reads it; ada takes it back; ben does not.
	if _, failures := world.read(world.Ben, world.Ada.ID, "people/a", t); len(failures) > 0 {
		t.Fatalf("ben reads it: %v", failures)
	}
	world.Call(t, world.Ada, fmt.Sprintf(`mutation { UnshareAgentPage(shareId: %q) }`, shareId))
	if _, failures := world.read(world.Ben, world.Ada.ID, "people/a", t); len(failures) == 0 {
		t.Error("ben still reads a page that was taken back")
	}
	world.Refused(t, world.Ada, fmt.Sprintf(`mutation { UnshareAgentPage(shareId: %q) }`, shareId))
}

// A circle's share reaches its members, and leaving the circle ends the
// reading at once.
func TestACircleShareEndsWhenTheReaderLeaves(t *testing.T) {
	t.Parallel()
	world := newPageShareWorld(t)
	world.Call(t, world.Ada, fmt.Sprintf(`mutation { ShareAgentPage(path: "people/a", granteeCircleId: %q) { id } }`, world.Home))
	if _, failures := world.read(world.Ben, world.Ada.ID, "people/a", t); len(failures) > 0 {
		t.Fatalf("a member reads it: %v", failures)
	}
	world.Call(t, world.Ben, fmt.Sprintf(`mutation { LeaveCircle(circleId: %q) }`, world.Home))
	if _, failures := world.read(world.Ben, world.Ada.ID, "people/a", t); len(failures) == 0 {
		t.Error("ben left the circle and still reads the page")
	}
}

// The preview is what the share shows, for a person the owner could share
// with, and nothing for anybody else.
func TestThePreviewIsExactlyWhatTheShareShows(t *testing.T) {
	t.Parallel()
	world := newPageShareWorld(t)
	selection := `page { path name opening isQuoteShared facts { number text evidenceSource evidenceQuote } edges { fromPath toPath } children { path } } reachedPageCount isReachedPageCountCut reachedPagePaths withheldFactCount`
	previewed := world.Call(t, world.Ada, fmt.Sprintf(`query { PreviewAgentPageShare(path: "people/a", granteeUserId: %q) { %s } }`, world.Ben.ID, selection))
	preview := previewed["PreviewAgentPageShare"].(map[string]any)
	if preview["reachedPageCount"].(float64) != 2 || preview["isReachedPageCountCut"] != false {
		t.Errorf("the share reaches people/a and the page under it: %v", preview)
	}
	if paths := fmt.Sprint(preview["reachedPagePaths"]); paths != "[people/a people/a/doctor]" || preview["withheldFactCount"].(float64) != 0 {
		t.Errorf("the pages the share reaches, and the facts it keeps back: %v", preview)
	}
	if fact := preview["page"].(map[string]any)["facts"].([]any)[0].(map[string]any); fact["evidenceQuote"] != "" {
		t.Errorf("no quote in a preview without quotes: %v", fact)
	}
	// Nothing is shared by previewing.
	if _, failures := world.read(world.Ben, world.Ada.ID, "people/a", t); len(failures) == 0 {
		t.Fatal("a preview is not a share")
	}

	world.share(t, "people/a", world.Ben, false)
	data, _ := world.read(world.Ben, world.Ada.ID, "people/a", t)
	actual := data["ReadSharedAgentPage"].(map[string]any)
	expected := preview["page"].(map[string]any)
	for _, key := range []string{"path", "name", "opening", "isQuoteShared"} {
		if fmt.Sprint(actual[key]) != fmt.Sprint(expected[key]) {
			t.Errorf("the preview's %s was %v and the share shows %v", key, expected[key], actual[key])
		}
	}
	if fmt.Sprint(actual["facts"]) != fmt.Sprint(expected["facts"]) || fmt.Sprint(actual["children"]) != fmt.Sprint(expected["children"]) {
		t.Errorf("the preview differs from the share:\n%v\n%v", expected, actual)
	}

	// For somebody the owner cannot share with, a page she does not have,
	// and a circle she is not in: not found.
	world.Refused(t, world.Ada, fmt.Sprintf(`query { PreviewAgentPageShare(path: "people/a", granteeUserId: %q) { reachedPageCount } }`, world.Cora.ID))
	world.Refused(t, world.Ada, fmt.Sprintf(`query { PreviewAgentPageShare(path: "people/nobody", granteeUserId: %q) { reachedPageCount } }`, world.Ben.ID))
	world.Refused(t, world.Ada, `query { PreviewAgentPageShare(path: "people/a", granteeCircleId: "nobody-has-this-id") { reachedPageCount } }`)
	// Ben has no pages of his own to preview.
	world.Refused(t, world.Ben, fmt.Sprintf(`query { PreviewAgentPageShare(path: "people/a", granteeUserId: %q) { reachedPageCount } }`, world.Ada.ID))
}

// The owner is told how many facts a share keeps back for their evidence, and
// the reader is shown none of them.
func TestThePreviewCountsTheFactsAShareKeepsBack(t *testing.T) {
	t.Parallel()
	world := newPageShareWorld(t)
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		ownerAgent, err := tx.GetAgentByUser(world.Ada.ID)
		if err != nil || ownerAgent == nil {
			t.Fatalf("GetAgentByUser: %v %v", ownerAgent, err)
		}
		for path, text := range map[string]string{"people/a": "Paid the boatyard.", "people/a/doctor": "Said the harbor opens early.", "projects/private": "Paid the florist."} {
			node, err := tx.GetAgentNode(ownerAgent.ID, path)
			if err != nil || node == nil {
				t.Fatalf("GetAgentNode %s: %v %v", path, node, err)
			}
			kind := models.EvidenceFinanceTransaction
			if path == "people/a/doctor" {
				kind = models.EvidenceRecordingPassage
			}
			if _, err := tx.AddAgentFact(&models.AgentFact{
				AgentID: ownerAgent.ID, NodeID: node.ID, Kind: models.FactPlain, Text: text, Confidence: 1,
				Evidence: []models.Evidence{{Kind: kind, ID: "a-private-record", Quote: "words from a private record"}},
			}); err != nil {
				t.Fatalf("AddAgentFact: %s", err)
			}
		}
	})
	previewed := world.Call(t, world.Ada, fmt.Sprintf(`query { PreviewAgentPageShare(path: "people/a", granteeUserId: %q) { withheldFactCount page { facts { text } } } }`, world.Ben.ID))
	preview := previewed["PreviewAgentPageShare"].(map[string]any)
	if preview["withheldFactCount"].(float64) != 2 {
		t.Errorf("the page's own fact and the one under it, and not the one outside the share: %v", preview)
	}
	if facts := preview["page"].(map[string]any)["facts"].([]any); len(facts) != 1 {
		t.Errorf("the preview shows what the reader would be shown: %v", facts)
	}
}

// The reader lists the roots shared with them, grouped by who shared them.
func TestTheReaderListsWhatIsSharedWithThem(t *testing.T) {
	t.Parallel()
	world := newPageShareWorld(t)
	world.share(t, "people/a", world.Ben, false)
	world.share(t, "projects/private", world.Ben, false)
	data := world.Call(t, world.Ben, `query { ListSharedAgentPages { ownerUserId ownerUsername ownerName ownerAvatarColorIndex path name opening } }`)
	rows := data["ListSharedAgentPages"].([]any)
	if len(rows) != 2 {
		t.Fatalf("two roots: %v", rows)
	}
	first := rows[0].(map[string]any)
	if first["ownerUserId"] != world.Ada.ID || first["ownerName"] != "Page-ada" || first["path"] != "people/a" || first["opening"] != "Lives by the sea" {
		t.Errorf("a root with its owner and opening: %v", first)
	}
}

// A search of what others shared finds pages and facts by words, only within
// what is shared with the caller, each hit saying whose it is, and nothing for
// a person nothing is shared with.
func TestTheReaderSearchesWhatIsSharedWithThem(t *testing.T) {
	t.Parallel()
	world := newPageShareWorld(t)
	world.share(t, "people/a", world.Ben, false)

	data := world.Call(t, world.Ben, `query { SearchSharedAgentPages(query: "doctor") { hasMoreHits hits { ownerUserId ownerUsername ownerName path name opening factNumber text } } }`)
	hits := data["SearchSharedAgentPages"].(map[string]any)["hits"].([]any)
	if len(hits) == 0 {
		t.Fatalf("nothing found for a word on a shared page: %v", data)
	}
	paths := map[string]bool{}
	for _, each := range hits {
		hit := each.(map[string]any)
		paths[hit["path"].(string)] = true
		if hit["ownerUserId"] != world.Ada.ID || hit["ownerUsername"] != world.Ada.Username {
			t.Errorf("a hit says whose it is: %v", hit)
		}
	}
	if !paths["people/a/doctor"] || paths["projects/private"] || paths["people/ab"] {
		t.Errorf("only shared pages are found: %v", paths)
	}

	// What is not shared is not found by a word on it, and a person nothing is
	// shared with finds nothing.
	if hits := world.Call(t, world.Ben, `query { SearchSharedAgentPages(query: "business") { hits { path } } }`)["SearchSharedAgentPages"].(map[string]any)["hits"].([]any); len(hits) != 0 {
		t.Errorf("a page that is not shared was found: %v", hits)
	}
	if hits := world.Call(t, world.Cora, `query { SearchSharedAgentPages(query: "doctor") { hits { path } } }`)["SearchSharedAgentPages"].(map[string]any)["hits"].([]any); len(hits) != 0 {
		t.Errorf("cora has nothing shared with her: %v", hits)
	}
	world.Refused(t, world.Ben, `query { SearchSharedAgentPages(query: "  ") { hits { path } } }`)
	world.Refused(t, world.Eve, `query { SearchSharedAgentPages(query: "doctor") { hits { path } } }`)
}

// A search says when it left hits out, and a first of nothing is the default
// rather than one hit.
func TestASharedSearchSaysWhenItLeftHitsOut(t *testing.T) {
	t.Parallel()
	world := newPageShareWorld(t)
	world.share(t, "people/a", world.Ben, false)

	search := func(arguments string) (int, bool) {
		t.Helper()
		data := world.Call(t, world.Ben, `query { SearchSharedAgentPages(query: "fact"`+arguments+`) { hasMoreHits hits { path } } }`)
		found := data["SearchSharedAgentPages"].(map[string]any)
		return len(found["hits"].([]any)), found["hasMoreHits"].(bool)
	}
	everything, hasMore := search("")
	if everything < 2 || hasMore {
		t.Fatalf("the page and its fact are found, and nothing was left out: %d %v", everything, hasMore)
	}
	if count, hasMore := search(", first: 1"); count != 1 || !hasMore {
		t.Errorf("first bounds the hits and the search says it left some out: %d %v", count, hasMore)
	}
	if count, hasMore := search(fmt.Sprintf(", first: %d", everything)); count != everything || hasMore {
		t.Errorf("exactly as many as there are is not more: %d %v", count, hasMore)
	}
	if count, hasMore := search(", first: 0"); count != everything || hasMore {
		t.Errorf("a first of nothing is the default: %d %v", count, hasMore)
	}
}
