package memoryjobs

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// DreamConsolidate rewrites the pages that changed, from their facts.
//
// A page's summary is the digest and its facts are the record, so a page
// that gained four facts today is a page whose opening no longer says
// what it is about.
func (self *Worker) DreamConsolidate(ctx context.Context, run *DreamRun, record *models.AgentDream, budget *DreamBudget) {
	var pages []*models.AgentNode
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		pages, err = tx.ListAgentNodesToConsolidate(run.Agent.ID, 0)
		return err
	}); err != nil {
		log.Warningf("cannot list the pages to rewrite: %s", err)
		return
	}
	// A few pages at once, as many as self.calls.RewriteConcurrency says: each rewrite
	// changes its own page and the facts on it and nothing else, so two
	// pages rewritten side by side touch no row in common. One at a time,
	// a night on a slower model spent its whole share on a hundred pages.
	slots := make(chan struct{}, self.calls.RewriteConcurrency)
	var group sync.WaitGroup
	for _, page := range pages {
		if ctx.Err() != nil || !budget.Left() {
			break
		}
		slots <- struct{}{}
		group.Add(1)
		go func() {
			defer deferutil.Recover()
			defer group.Done()
			defer func() { <-slots }()
			if self.ConsolidatePage(ctx, run, record, page, budget) {
				budget.CountOne(&record.Rewritten)
			}
		}()
	}
	group.Wait()
}

// ConsolidatePage rewrites one page and merges what it says twice.
func (self *Worker) ConsolidatePage(ctx context.Context, run *DreamRun, record *models.AgentDream, page *models.AgentNode, budget *DreamBudget) bool {
	// When the facts were read, which is what the page is marked with at
	// the end: a fact added while the model was answering is newer than
	// this, so the page is due again. Marking it with the time the write
	// finished put such a fact behind the mark, and it was never summarized
	// until it changed again.
	readAt := time.Now()
	var facts []*models.AgentFact
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		facts, err = self.graph.NewestFacts(tx, run.Agent.ID, page.ID)
		return err
	}); err != nil {
		return false
	}
	// A page with no facts left and an opening still on it: the opening
	// was written from facts that are gone, so it goes, and no model is
	// asked anything.
	if len(facts) == 0 {
		if strings.TrimSpace(page.Summary) == "" {
			return false
		}
		if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
			tx.AsActor(models.ActorDream)
			if _, err := tx.SetAgentNodeSummary(page.AgentID, page.ID, ""); err != nil {
				return err
			}
			return tx.MarkAgentNodeConsolidated(page.ID, readAt)
		}); err != nil {
			log.Warningf("cannot clear the opening of %q: %s", page.Path, err)
			return false
		}
		return true
	}

	var lines []string
	for _, fact := range facts {
		lines = append(lines, fmt.Sprintf("#%d %s", fact.Number, fact.Line()))
	}
	prompt, err := self.calls.Render("consolidate.txt", map[string]any{
		"KnowledgeLanguage": self.calls.KnowledgeLanguage(run.Agent, run.Owner),
		"PersonName":        self.calls.PersonName(run.Owner),
		"Path":              page.Path,
		"Name":              page.Name,
		"Kind":              string(page.Kind),
		"Existing":          page.Summary,
		"Facts":             lines,
	})
	if err != nil {
		return false
	}
	said, err := run.Think(ctx, budget, "Rewrote the opening of "+page.Path, prompt, false)
	if err != nil {
		log.Warningf("cannot rewrite %q: %s", page.Path, err)
		return false
	}
	// Said rather than shrugged at. A phase that gives up in silence is
	// how a page with thirteen wordings of one sentence sat there for a
	// week while the log reported six pages rewritten.
	//
	// And an answer that could not be read leaves the page as it was.
	// `{}` and an error object used to read as an empty opening, and the
	// page's summary was blanked.
	answer, isValid, problem := self.calls.ReadConsolidation(said)
	if !isValid {
		log.Warningf("cannot rewrite %q: %s", page.Path, problem)
		return false
	}

	// An empty opening is an answer, not a failure: a page whose facts
	// say no more than its own name is better with nothing at the top
	// than with a paragraph saying so at length. The merges below are
	// still worth making, so the pass carries on.
	// The prompt says to write "" for no opening, and a model that writes
	// the two characters is answering as asked: an opening of two quote
	// marks is no opening.
	// Kept whole: an opening cut to a length where it is stored lost its
	// last sentences with nothing to say they had been written.
	summary := strings.Trim(strings.TrimSpace(answer.Summary), "\"'\u201c\u201d")
	if strings.EqualFold(summary, "null") {
		summary = ""
	}
	// Counted, because nothing counted it: the number was in the model,
	// the migration and the dashboard, and every night reported none.
	merged := 0
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		// The opening and nothing else. The whole page used to be saved
		// from the copy read before the model was asked, which put back a
		// rename, an alias, a pin made in the meantime, and brought back a
		// page archived in the meantime by writing it as not dormant.
		if _, err := tx.SetAgentNodeSummary(page.AgentID, page.ID, summary); err != nil {
			return err
		}
		if merged, err = self.graph.MergeSaidTwice(tx, page.AgentID, facts, answer.Same); err != nil {
			return err
		}
		return tx.MarkAgentNodeConsolidated(page.ID, readAt)
	}); err != nil {
		log.Warningf("cannot rewrite %q: %s", page.Path, err)
		return false
	}
	// Under the budget's lock: pages are rewritten several at once, and
	// the night's counts are shared between them.
	budget.mutex.Lock()
	defer budget.mutex.Unlock()
	record.Merged += merged
	return true
}

// ConsolidateAnswer is what the rewrite of a page answers with.
type ConsolidateAnswer struct {
	Summary string  `json:"summary"`
	Same    [][]int `json:"same"`
}
