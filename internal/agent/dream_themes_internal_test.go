package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// promptedProvider answers each call with what answer makes of its
// prompt, and keeps every prompt it was sent.
func promptedProvider(t *testing.T, answer func(prompt string) string) (*httptest.Server, func() []string) {
	t.Helper()
	var mutex sync.Mutex
	var prompts []string
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var asked struct {
			Stream   bool `json:"stream"`
			Messages []struct {
				Content any `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(body, &asked)
		prompt := string(body)
		func() {
			mutex.Lock()
			defer mutex.Unlock()
			prompts = append(prompts, prompt)
		}()
		content, err := json.Marshal(answer(prompt))
		if err != nil {
			t.Errorf("json.Marshal: %s", err)
		}
		if asked.Stream {
			writer.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(writer, "data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}],\"usage\":{}}\n\ndata: [DONE]\n\n", content)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(writer, `{"choices":[{"message":{"role":"assistant","content":%s},"finish_reason":"stop"}],"usage":{}}`, content)
	}))
	t.Cleanup(provider.Close)
	return provider, func() []string {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]string(nil), prompts...)
	}
}

// namingAnswer names a group after the members its prompt shows: the
// block between the members tags, as the request body escapes them.
func namingAnswer(prompt string) string {
	members := prompt
	if start := strings.Index(prompt, `\u003cmembers\u003e`); start >= 0 {
		members = prompt[start:]
		if end := strings.Index(members, `\u003c/members\u003e`); end >= 0 {
			members = members[:end]
		}
	}
	switch {
	case strings.Contains(prompt, "These are themes"):
		return `{"name": "Outdoor life", "opening": "Orchards and tides."}`
	case strings.Contains(members, "orchard"):
		return `{"name": "Orchard work", "opening": "The orchard and its trees."}`
	case strings.Contains(members, "tide"):
		return `{"name": "Tide tables", "opening": "Reading the tides."}`
	}
	return `{"sections":[{"heading":"What it is","text":"A group of pages."}],"citedPages":[],"citedFiles":[]}`
}

// themeGraphWorld makes two groups of four linked pages, joined by one
// link, and answers with the ids by path.
func themeGraphWorld(t *testing.T, database db.Database, agentId string) map[string]string {
	t.Helper()
	idByPath := map[string]string{}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for _, group := range [][]string{
			{"projects/orchard-north", "projects/orchard-south", "projects/orchard-east", "projects/orchard-west"},
			{"topics/tide-spring", "topics/tide-neap", "topics/tide-ebb", "topics/tide-flood"},
		} {
			for _, path := range group {
				page, err := tx.PutAgentNode(&models.AgentNode{AgentID: agentId, Path: path, Kind: models.NodeTopic, Name: models.LastSegment(path)})
				if err != nil {
					t.Fatalf("PutAgentNode: %s", err)
				}
				idByPath[path] = page.ID
			}
			for left := range group {
				for right := left + 1; right < len(group); right++ {
					link(t, tx, agentId, idByPath[group[left]], idByPath[group[right]])
				}
			}
		}
		link(t, tx, agentId, idByPath["projects/orchard-west"], idByPath["topics/tide-spring"])
	})
	return idByPath
}

func link(t *testing.T, tx db.Transaction, agentId, fromId, toId string) {
	t.Helper()
	if err := tx.PutAgentEdge(&models.AgentEdge{
		AgentID: agentId, FromID: fromId, ToID: toId, Relation: models.EdgeRelatedTo, Weight: 1, Status: models.EdgeStated,
		Evidence: []models.Evidence{{Kind: models.EvidenceConversation, Quote: "said so"}},
	}); err != nil {
		t.Fatalf("PutAgentEdge: %s", err)
	}
}

// themeMembers is the paths a theme's own links point at.
func themeMembers(t *testing.T, tx db.Transaction, agentId, themePath string) []string {
	t.Helper()
	theme := mustPage(t, tx, agentId, themePath)
	edges, err := tx.ListAgentEdges(agentId, theme.ID)
	if err != nil {
		t.Fatalf("ListAgentEdges: %s", err)
	}
	var members []string
	for _, edge := range edges {
		if edge.FromID == theme.ID && edge.Relation == models.EdgeAboutPlace && isThemeOwnLink(edge) {
			members = append(members, edge.ToPath)
		}
	}
	return members
}

// A night finds two groups joined by one link as two themes, groups the
// two as a theme of themes, and names all three; the next night keeps
// them where they are as a member moves and another joins, asking the
// model nothing; and when a group comes apart its theme sleeps.
func TestTheNightKeepsThemesInTwoLevels(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	provider, sentPrompts := promptedProvider(t, namingAnswer)
	worker, run := digestSplitWorld(t, database, provider.URL)
	idByPath := themeGraphWorld(t, database, run.Agent.ID)

	var memberInputsBefore string
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if memberInputsBefore, err = tx.AgentNodeOverviewInputs(run.Agent.ID, idByPath["projects/orchard-north"]); err != nil {
			t.Fatalf("AgentNodeOverviewInputs: %s", err)
		}
	})

	record := &models.AgentDream{}
	worker.dreamThemes(t.Context(), run, record, newDreamBudget(worker.settings.Configuration(), run.Agent, 0))
	if record.ThemesMade != 3 || len(sentPrompts()) != 3 {
		t.Fatalf("%d themes made with %d calls; two themes and one of themes were due", record.ThemesMade, len(sentPrompts()))
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if got := themeMembers(t, tx, run.Agent.ID, "themes/outdoor-life/orchard-work"); len(got) != 4 {
			t.Errorf("the orchard theme's members are %v", got)
		}
		if got := themeMembers(t, tx, run.Agent.ID, "themes/outdoor-life/tide-tables"); len(got) != 4 {
			t.Errorf("the tide theme's members are %v", got)
		}
		outdoor := mustPage(t, tx, run.Agent.ID, "themes/outdoor-life")
		if outdoor.Kind != models.NodeTopic || outdoor.Summary != "Orchards and tides." {
			t.Errorf("the theme of themes is %+v", outdoor)
		}
		// A theme's links to a page are not what the page is written from.
		memberInputsAfter, err := tx.AgentNodeOverviewInputs(run.Agent.ID, idByPath["projects/orchard-north"])
		if err != nil {
			t.Fatalf("AgentNodeOverviewInputs: %s", err)
		}
		if memberInputsAfter != memberInputsBefore {
			t.Errorf("joining a theme made a member's overview due")
		}
		due, err := tx.ListAgentThemesForOverview(run.Agent.ID, 10)
		if err != nil {
			t.Fatalf("ListAgentThemesForOverview: %s", err)
		}
		// The theme of themes waits for the themes under it, which are
		// due as well.
		if paths := pathsOf(due); len(paths) != 2 || strings.Contains(strings.Join(paths, " "), "themes/outdoor-life ") ||
			paths[0] == "themes/outdoor-life" || paths[1] == "themes/outdoor-life" {
			t.Errorf("the themes ready for an overview are %v", paths)
		}
	})

	// The overviews: a theme is written from its members, and the theme
	// of themes last.
	overviews := &models.AgentDream{}
	worker.dreamOverviews(t.Context(), run, overviews, newDreamBudget(worker.settings.Configuration(), run.Agent, 0))
	var themePrompt string
	for _, prompt := range sentPrompts() {
		if strings.Contains(prompt, `## The page\n\nthemes/outdoor-life/orchard-work `) {
			themePrompt = prompt
		}
	}
	if !strings.Contains(themePrompt, "This page is a theme") || !strings.Contains(themePrompt, "### projects/orchard-north") {
		t.Errorf("the theme's overview was not written from its members: %q", themePrompt)
	}

	// A member moves and another page joins the group: the theme keeps
	// its path and nothing is named.
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if _, err := tx.MoveAgentNode(run.Agent.ID, "projects/orchard-north", "topics"); err != nil {
			t.Fatalf("MoveAgentNode: %s", err)
		}
		page, err := tx.PutAgentNode(&models.AgentNode{AgentID: run.Agent.ID, Path: "projects/orchard-cider", Kind: models.NodeProject, Name: "cider"})
		if err != nil {
			t.Fatalf("PutAgentNode: %s", err)
		}
		for _, path := range []string{"projects/orchard-south", "projects/orchard-east", "projects/orchard-west"} {
			link(t, tx, run.Agent.ID, page.ID, idByPath[path])
		}
	})
	asked := len(sentPrompts())
	again := &models.AgentDream{}
	worker.dreamThemes(t.Context(), run, again, newDreamBudget(worker.settings.Configuration(), run.Agent, 0))
	if again.ThemesMade != 0 || len(sentPrompts()) != asked {
		t.Errorf("a night with the same groups made %d themes and asked %d times", again.ThemesMade, len(sentPrompts())-asked)
	}
	if again.ThemesUpdated != 1 {
		t.Errorf("%d themes updated; the orchard gained a member", again.ThemesUpdated)
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		got := themeMembers(t, tx, run.Agent.ID, "themes/outdoor-life/orchard-work")
		if len(got) != 5 || !strings.Contains(strings.Join(got, " "), "topics/orchard-north") {
			t.Errorf("the orchard theme's members are %v", got)
		}
	})

	// The tides come apart: their theme sleeps, keeping its links, the
	// theme of themes has one theme left and sleeps too, and the orchard
	// theme moves up to stand on its own.
	var tideLinks [][2]string
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for _, edge := range mustEdges(t, tx, run.Agent.ID) {
			if edge.Relation == models.EdgeRelatedTo && strings.HasPrefix(edge.ToPath, "topics/tide-") {
				tideLinks = append(tideLinks, [2]string{edge.FromID, edge.ToID})
				if err := tx.DeleteAgentEdge(run.Agent.ID, edge.FromID, edge.ToID, edge.Relation); err != nil {
					t.Fatalf("DeleteAgentEdge: %s", err)
				}
			}
		}
	})
	apart := &models.AgentDream{}
	worker.dreamThemes(t.Context(), run, apart, newDreamBudget(worker.settings.Configuration(), run.Agent, 0))
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if tides := mustPage(t, tx, run.Agent.ID, "themes/outdoor-life/tide-tables"); !tides.Dormant {
			t.Errorf("the tide theme is still awake")
		}
		if got := themeMembers(t, tx, run.Agent.ID, "themes/outdoor-life/tide-tables"); len(got) != 4 {
			t.Errorf("the sleeping tide theme kept members %v", got)
		}
		if outdoor := mustPage(t, tx, run.Agent.ID, "themes/outdoor-life"); !outdoor.Dormant {
			t.Errorf("the theme of themes with one theme left is still awake")
		}
		if orchard, err := tx.GetAgentNode(run.Agent.ID, "themes/orchard-work"); err != nil || orchard == nil || orchard.Dormant {
			t.Errorf("the orchard theme did not move up: %v %v", orchard, err)
		}
	})

	// The tides come back the next night: their theme wakes where it was,
	// with nothing named again.
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for _, tideLink := range tideLinks {
			link(t, tx, run.Agent.ID, tideLink[0], tideLink[1])
		}
	})
	asked = len(sentPrompts())
	back := &models.AgentDream{}
	worker.dreamThemes(t.Context(), run, back, newDreamBudget(worker.settings.Configuration(), run.Agent, 0))
	if back.ThemesMade != 0 || len(sentPrompts()) != asked {
		t.Errorf("the tides coming back made %d themes and asked %d times", back.ThemesMade, len(sentPrompts())-asked)
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		tides := mustPage(t, tx, run.Agent.ID, "themes/outdoor-life/tide-tables")
		if tides.Dormant {
			t.Errorf("the tide theme did not wake")
		}
		if outdoor := mustPage(t, tx, run.Agent.ID, "themes/outdoor-life"); outdoor.Dormant {
			t.Errorf("the theme of themes did not wake")
		}
	})
}

func mustEdges(t *testing.T, tx db.Transaction, agentId string) []*models.AgentEdge {
	t.Helper()
	edges, err := tx.ListAgentEdgesByRelation(agentId, models.EdgeRelatedTo)
	if err != nil {
		t.Fatalf("ListAgentEdgesByRelation: %s", err)
	}
	return edges
}

func pathsOf(pages []*models.AgentNode) []string {
	paths := make([]string, 0, len(pages))
	for _, page := range pages {
		paths = append(paths, page.Path)
	}
	return paths
}

// A night of naming stops at the budget: a group it cannot pay to name
// is left for tomorrow, and nothing is made without a name.
func TestThemesAreNotNamedWithoutBudget(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	provider, sentPrompts := promptedProvider(t, namingAnswer)
	worker, run := digestSplitWorld(t, database, provider.URL)
	themeGraphWorld(t, database, run.Agent.ID)

	record := &models.AgentDream{}
	worker.dreamThemes(t.Context(), run, record, &dreamBudget{exhausted: true})
	if record.ThemesMade != 0 || len(sentPrompts()) != 0 {
		t.Errorf("a night with nothing left made %d themes and asked %d times", record.ThemesMade, len(sentPrompts()))
	}
}

// A large theme's parts are themes under it, each linked to its own
// pages; the large theme keeps its links to all of them, and a later
// night that finds the same parts keeps their pages where they are.
func TestThePartsOfALargeThemeAreThemesUnderIt(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	_, run := digestSplitWorld(t, database, "http://127.0.0.1:1")
	partIds := map[string][]string{}
	var allIds []string
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for _, part := range []string{"hives", "honey"} {
			for index := range 3 {
				page, err := tx.PutAgentNode(&models.AgentNode{AgentID: run.Agent.ID, Path: fmt.Sprintf("topics/%s-%d", part, index), Kind: models.NodeTopic, Name: part})
				if err != nil {
					t.Fatalf("PutAgentNode: %s", err)
				}
				partIds[part] = append(partIds[part], page.ID)
				allIds = append(allIds, page.ID)
			}
		}
	})
	write := func(levelOne *plannedTheme, parts ...*plannedTheme) {
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			tx.AsActor(models.ActorDream)
			themePages, err := tx.ListAgentNodesUnder(run.Agent.ID, models.PathThemes, themeListed)
			if err != nil {
				t.Fatal(err)
			}
			aboutEdges, err := tx.ListAgentEdgesByRelation(run.Agent.ID, models.EdgeAboutPlace)
			if err != nil {
				t.Fatal(err)
			}
			levelOneKnown, levelTwoKnown := knownThemes(themePages, aboutEdges)
			for _, plan := range append([]*plannedTheme{levelOne}, parts...) {
				if plan.name == "" {
					plan.known = matchTheme(plan.memberIds, levelOneKnown)
				}
			}
			if err := writeThemes(tx, run.Agent.ID, &models.AgentDream{}, []*plannedTheme{levelOne}, nil, parts, levelOneKnown, levelTwoKnown); err != nil {
				t.Fatalf("writeThemes: %s", err)
			}
		})
	}
	beekeeping := &plannedTheme{name: "Beekeeping", memberIds: allIds}
	write(beekeeping,
		&plannedTheme{name: "Hives", memberIds: partIds["hives"], parent: beekeeping},
		&plannedTheme{name: "Honey", memberIds: partIds["honey"], parent: beekeeping})
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if got := themeMembers(t, tx, run.Agent.ID, "themes/beekeeping"); len(got) != 6 {
			t.Errorf("the large theme's members are %v", got)
		}
		for _, part := range []string{"hives", "honey"} {
			if got := themeMembers(t, tx, run.Agent.ID, "themes/beekeeping/"+part); len(got) != 3 {
				t.Errorf("the %s part's members are %v", part, got)
			}
		}
	})

	// The same parts again, found by their members.
	again := &plannedTheme{memberIds: allIds}
	write(again,
		&plannedTheme{memberIds: partIds["hives"], parent: again},
		&plannedTheme{memberIds: partIds["honey"], parent: again})
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for _, path := range []string{"themes/beekeeping", "themes/beekeeping/hives", "themes/beekeeping/honey"} {
			if page := mustPage(t, tx, run.Agent.ID, path); page.Dormant {
				t.Errorf("%s is asleep", path)
			}
		}
	})
}

// A part is named against the theme it is part of and the names already
// taken, so it is not called what its parent or a sibling is.
func TestAPartIsNamedApartFromItsThemeAndOthers(t *testing.T) {
	t.Parallel()
	prompt, err := render("theme_name.txt", map[string]any{
		"KnowledgeLanguage": "English",
		"PersonName":        "Robin",
		"Members":           []string{"topics/hives-0 — hives"},
		"IsGroupOfThemes":   false,
		"ParentName":        "Beekeeping",
		"TakenNames":        lastNames([]string{"Beekeeping", "Honey"}, themeNamingTakenMost),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range []string{`part of the theme "Beekeeping"`, "- Beekeeping", "- Honey"} {
		if !strings.Contains(prompt, wanted) {
			t.Errorf("the prompt does not say %q", wanted)
		}
	}
	top, err := render("theme_name.txt", map[string]any{
		"KnowledgeLanguage": "English",
		"PersonName":        "Robin",
		"Members":           []string{"topics/hives-0 — hives"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(top, "part of the theme") || strings.Contains(top, "already used") {
		t.Errorf("a theme at the top with no names taken is told of a parent or of names: %s", top)
	}
	if got := lastNames([]string{"a", "b", "c"}, 2); len(got) != 2 || got[0] != "b" {
		t.Errorf("lastNames kept %v", got)
	}
}
