package agent

import (
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"time"
)

// mergeSaidTwice folds the pairs a rewrite called one statement, and says
// how many it folded.
//
// A pair the model called the same thing: the older keeps its number, the
// newer goes dormant behind it. Never deleted -- what it said is still
// readable, and a merge the person disagrees with can be undone.
//
// Every pair is resolved against the page as the pairs before it left it,
// not against the numbering the model was shown. The model answers with
// overlapping pairs -- [[5,3],[5,7]] -- and with chains -- [[1,2],[2,3]]
// -- and both are reasonable answers to "which of these say the same
// thing". Applied from the snapshot, the second pair of each folded a
// live fact behind a row the first pair had already retired, so the page
// stated neither of them and the citation trail led to a dormant row.
func mergeSaidTwice(tx db.Transaction, agentId string, facts []*models.AgentFact, same [][]int) (int, error) {
	byNumber := map[int]*models.AgentFact{}
	readAt := map[string]time.Time{}
	for _, fact := range facts {
		byNumber[fact.Number] = fact
		readAt[fact.ID] = fact.ModifiedAt
	}
	// The rows this pass itself has changed, which are as it left them
	// rather than as they were read.
	touched := map[string]bool{}
	// isAsRead says whether a row is still what the model was shown, or
	// what this pass made of it. A row changed by somebody else while the
	// model was answering -- struck, edited, folded -- is not what the
	// model judged, and a merge applied to it would be applied to a state
	// nobody looked at.
	isAsRead := func(fact *models.AgentFact) bool {
		if touched[fact.ID] {
			return true
		}
		seen, wasRead := readAt[fact.ID]
		return wasRead && fact.ModifiedAt.Equal(seen)
	}
	merged := 0
	for _, pair := range same {
		if len(pair) != 2 {
			continue
		}
		// The pair is given best first, because one fact can say
		// everything another says and more.
		best, other := byNumber[pair[0]], byNumber[pair[1]]
		if best == nil || other == nil || best.ID == other.ID {
			continue
		}
		bestNow, err := survivingFact(tx, agentId, best.ID)
		if err != nil {
			return merged, err
		}
		otherNow, err := survivingFact(tx, agentId, other.ID)
		if err != nil {
			return merged, err
		}
		// Both rows already gone, or already folded into one another:
		// there is nothing left of this pair to merge.
		if bestNow == nil || otherNow == nil || bestNow.ID == otherNow.ID {
			continue
		}
		if !isAsRead(bestNow) || !isAsRead(otherNow) {
			continue
		}
		// The model reads the words; it does not get to call an event on
		// one day and the same event on another one statement, or a state
		// and an event. See couldBeOneStatement.
		if !couldBeOneStatement(bestNow, otherNow) {
			continue
		}
		// Keep the lower number so existing citations still resolve.
		// The better wording moves onto that row.
		keep, gone := bestNow, otherNow
		if otherNow.Number < bestNow.Number {
			keep, gone = otherNow, bestNow
		}
		// The wording that survives brings its own standing with it. A
		// sentence the agent inferred, moved onto a row the person stated,
		// used to keep that row's standing: an inferred sentence ended up
		// as a stated fact at full confidence. So the survivor stands where
		// its words stand. And where those words say more than the other
		// fact does and stand on softer ground, the two are not one
		// statement said twice: the richer one keeps its own row, its own
		// evidence and its own uncertainty.
		wording := bestNow
		if wording.ID != keep.ID && addsInformation(wording.Text, keep.Text) && !atLeastAsWellEvidenced(wording, keep) {
			continue
		}
		// Nor is a pair one statement when the other words, which go,
		// say something the kept words do not: a name or a number would
		// leave the page with them. A model once paired "job state is
		// kept in one store" with "moving it to another was proposed and
		// rejected", kept the first, and the rejection, still true, stood
		// behind a sentence that never said it.
		if addsInformation(otherNow.Text, wording.Text) {
			continue
		}
		if _, err := tx.UpdateAgentFact(agentId, gone.ID, func(fact *models.AgentFact) error {
			fact.SupersededBy = keep.ID
			return nil
		}); err != nil {
			return merged, err
		}
		if _, err := tx.UpdateAgentFact(agentId, keep.ID, func(fact *models.AgentFact) error {
			fact.Text = wording.Text
			fact.Inferred, fact.Confidence = wording.Inferred, wording.Confidence
			takeTheDateOf(fact, gone)
			fact.Evidence = models.MergeEvidence(fact.Evidence, gone.Evidence)
			return nil
		}); err != nil {
			return merged, err
		}
		touched[keep.ID], touched[gone.ID] = true, true
		merged++
	}
	return merged, nil
}

// survivingFact is the row a fact has become: itself, or whatever it was
// folded into, following the chain. Nil where nothing of it is left --
// struck, or deleted under us.
//
// Read back rather than taken from the caller's list, because the pair
// before this one may have moved the wording onto the row this one is
// about.
func survivingFact(tx db.Transaction, agentId, factId string) (*models.AgentFact, error) {
	// A page holds a few hundred facts and a fold chain is a few rows
	// long; this is only here so that a cycle written by an older build
	// cannot spin.
	for hop := 0; hop < 32; hop++ {
		found, err := tx.GetAgentFacts(agentId, []string{factId})
		if err != nil || len(found) == 0 {
			return nil, err
		}
		if found[0].SupersededBy == "" {
			if found[0].Dormant {
				return nil, nil
			}
			return found[0], nil
		}
		factId = found[0].SupersededBy
	}
	return nil, nil
}

// pageFactsRewritten is how many of a page's facts its opening and its
// overview are written from.
const pageFactsRewritten = 200

// newestFactsOf is the last facts filed on a page, in number order. The
// first two hundred by number were the oldest two hundred, so on a page
// larger than that what was learned last never reached its opening or its
// overview, which are what recall carries first. Every fact is read, the
// newest are kept: a page past forty facts is divided, so the whole page
// is a few hundred rows at the most.
func newestFactsOf(tx db.Transaction, agentId, pageId string, most int) ([]*models.AgentFact, error) {
	facts, err := tx.ListAgentFacts(agentId, pageId, false, 100000)
	if err != nil || len(facts) <= most {
		return facts, err
	}
	return facts[len(facts)-most:], nil
}
