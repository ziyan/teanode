package memoryjobs

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// dreamDigest works through what arrived and files what it taught.
//
// By priority rather than by order, because six hundred thousand threads
// will never all be read: what the person pinned, then what they started,
// then what they answered, then the rest newest first. And when the
// backlog is larger than anybody would wait for, a stretch at a time
// instead of an item at a time -- coarser, complete, and marked so it can
// be done again finely later.
func (self *Agent) dreamDigest(ctx context.Context, run *Run, record *models.AgentDream, budget *dreamBudget) {
	previous := int64(-1)
	for ctx.Err() == nil && budget.left() {
		var waiting []*models.AgentDocument
		var backlog int64
		if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
			waiting, backlog, err = tx.ListAgentDocumentsToDigest(run.Agent.ID, chatNamesOf(run.Owner), dreamDigestPage)
			return err
		}); err != nil {
			log.Warningf("cannot list what is waiting to be read: %s", err)
			return
		}
		// The backlog is what waited when the night began reading; the
		// reading at the night's end does not restate it smaller.
		if previous < 0 && record.Backlog == 0 {
			record.Backlog = int(backlog)
		}
		// A page that left the backlog as it was read nothing: the model
		// did not answer, or what it was shown has no words. Asking again
		// would only repeat that.
		if len(waiting) == 0 || (previous >= 0 && backlog >= previous) {
			return
		}
		previous = backlog
		if self.digestPage(ctx, run, record, budget, waiting) {
			return
		}
	}
	self.noteReadingNeverStarted(ctx, run, record, budget)
}

// noteReadingNeverStarted writes on the night's row why the reading stopped
// when it could not read at all (nothing was read tonight), because the day's allowance was already
// spent or the provider refused, while documents are waiting. The loop above
// records the reason itself once a batch goes unanswered; with no batch ever
// sent, nothing else would say so, and the night would look like one that
// caught up.
func (self *Agent) noteReadingNeverStarted(ctx context.Context, run *Run, record *models.AgentDream, budget *dreamBudget) {
	if ctx.Err() != nil || budget.left() || record.LastError != "" || record.Digested > 0 {
		return
	}
	var backlog int64
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		_, backlog, err = tx.ListAgentDocumentsToDigest(run.Agent.ID, chatNamesOf(run.Owner), 1)
		return err
	}); err != nil {
		log.Warningf("cannot count what is waiting to be read: %s", err)
		return
	}
	if backlog == 0 {
		return
	}
	if record.Backlog == 0 {
		record.Backlog = int(backlog)
	}
	record.LastError = budget.whyItStopped()
}

// digestTier mirrors the priority tiers of ListAgentDocumentsToDigest: a
// chat the person took part in, a journal entry, a commit, any other chat
// (a coding agent's session, which is only offered when the person is not
// in it), and everything else. The order inside the last tier is not the
// query's file ranks.
func digestTier(document *models.AgentDocument, names []string) int {
	switch document.Kind {
	case models.DocumentChat:
		if takesPart(document, names) {
			return 0
		}
		return 3
	case models.DocumentJournal:
		return 1
	case models.DocumentCommit:
		return 2
	}
	return 4
}

// sortDigestPage orders a page by tier, then by source inside a tier.
func sortDigestPage(waiting []*models.AgentDocument, names []string) {
	sort.SliceStable(waiting, func(left, right int) bool {
		leftTier, rightTier := digestTier(waiting[left], names), digestTier(waiting[right], names)
		if leftTier != rightTier {
			return leftTier < rightTier
		}
		return waiting[left].SourceID < waiting[right].SourceID
	})
}

// takesPart says whether one of the names is among a chat unit's participants.
func takesPart(document *models.AgentDocument, names []string) bool {
	var participants []string
	switch listed := document.Metadata["participants"].(type) {
	case []string:
		participants = listed
	case []any:
		for _, participant := range listed {
			name, _ := participant.(string)
			participants = append(participants, name)
		}
	}
	for _, participant := range participants {
		// Exactly as the query that listed the page matches them
		// (jsonb_exists_any), so the two never rank a unit differently.
		if slices.Contains(names, participant) {
			return true
		}
	}
	return false
}

// digestPage reads one page of what is waiting, and says whether the reading
// has to stop: the allowance is gone, or the model has gone quiet.
func (self *Agent) digestPage(ctx context.Context, run *Run, record *models.AgentDream, budget *dreamBudget, waiting []*models.AgentDocument) bool {
	// Never coarsely. Reading titles instead of contents made pages and
	// no facts -- twenty-eight of them with nothing on them -- and a
	// backlog is pacing: what is not read tonight is read on a later
	// night, in full, in the order that matters.
	record.Coarse = false

	waiting, characters := self.markTinyRead(ctx, run, waiting)
	// How much of a document the reading is shown: all of it.
	shownOf := func(document *models.AgentDocument) int64 {
		return characters[document.ID]
	}

	// Batches go to the model a few at a time where it has the slots: a
	// service metered by the call gets one, a model of the person's own
	// as many as it can take. Each batch marks its own documents read as
	// it finishes, so a night that ends between batches loses nothing.
	// A batch is one source's documents. The night's order puts the
	// person's own material before a coding agent's sessions, and where
	// that order crossed from one source into another inside a batch the
	// model carried the page it had just filed to across the line. So the
	// page is sorted by the order's tier and then by source: the tiers
	// keep their order, and inside one the documents of a source come
	// together, which matters for coding sources that interleave heavily
	// newest first. A batch is cut where the source changes.
	sortDigestPage(waiting, chatNamesOf(run.Owner))
	var mutex sync.Mutex
	complete := dreamDigestCompletion(record, budget, &mutex)
	var group sync.WaitGroup
	slots := make(chan struct{}, dreamScanConcurrency)
	stopped := false
	// Batches the model has not answered, in a row. One is a slow answer
	// on a long batch -- a stream that ran past the request timeout
	// happened about once an hour on the local model -- and a night that
	// stopped reading at the first of those read sixty documents of the
	// two hundred and forty it had time for. Three in a row is a model
	// that is not answering tonight.
	silent := 0
	// Whether any batch of this page was answered, and whether any was left
	// unanswered while the reading still had its time and its allowance.
	hasAnswered, hasUnanswered := false, false
	for start := 0; start < len(waiting); {
		halt := func() bool {
			mutex.Lock()
			defer mutex.Unlock()
			return stopped
		}()
		if halt || ctx.Err() != nil || !budget.left() {
			break
		}
		// A batch ends at twenty documents, at the source's end, or where
		// what it is shown of them would pass digestBatchRunes: read
		// whole, a few long conversations fill a call. A document longer
		// than a call on its own is read in parts, in calls of its own.
		end := start + 1
		shown := shownOf(waiting[start])
		for end < len(waiting) && end < start+dreamBatch && waiting[end].SourceID == waiting[start].SourceID && shown <= digestBatchRunes {
			next := shownOf(waiting[end])
			if shown+next > digestBatchRunes {
				break
			}
			shown += next
			end++
		}
		batch := waiting[start:end]
		start = end
		isInParts := len(batch) == 1 && shown > digestBatchRunes
		slots <- struct{}{}
		group.Add(1)
		go func() {
			defer deferutil.Recover()
			defer group.Done()
			defer func() { <-slots }()
			var answered bool
			_ = deferutil.Protect(func() error {
				if isInParts {
					_, answered = self.digestInParts(ctx, run, batch[0], budget, complete)
				} else {
					_, answered = self.digestBatch(ctx, run, batch, budget, record.Coarse, complete)
				}
				return nil
			})
			mutex.Lock()
			defer mutex.Unlock()
			if !answered {
				// What it did not read waits for a night when it
				// answers: the batch is not marked read. The reading
				// goes on past one silence and stops at the third.
				if !budget.left() {
					// Except that a batch the allowance could not pay
					// for is not a silence, and blaming the model for
					// the night running out of tokens reads as a fault
					// on the dream's row.
					//
					// It is not a night that caught up either, and
					// saying nothing made it look like one: a night
					// that read nothing and reported nothing wrong is
					// how bootstrapping decides the backlog is done,
					// so a provider that refused every call switched
					// catching up off with fifty thousand documents
					// still waiting. Say what stopped it instead.
					if record.LastError == "" {
						record.LastError = budget.whyItStopped()
					}
					stopped = true
					return
				}
				// A batch cut off by the end of the reading's time
				// is not a silence either: a night that used all of
				// its reading time is healthy, and the next night
				// carries on from where it was.
				if ctx.Err() != nil {
					return
				}
				hasUnanswered = true
				silent++
				if silent >= dreamSilences {
					record.LastError = readingStopReason(self.budgetNow(ctx, run))
					stopped = true
				}
				return
			}
			hasAnswered = true
			silent = 0
		}()
	}
	group.Wait()
	// A page with fewer batches than dreamSilences never reaches the
	// count above, so every batch failing would leave the row saying
	// nothing was wrong. Said as the loop says it when the model is quiet.
	if hasUnanswered && !hasAnswered && !stopped && ctx.Err() == nil && record.LastError == "" {
		record.LastError = readingStopReason(self.budgetNow(ctx, run))
		stopped = true
	}
	return stopped
}

// markTinyRead marks read, without a call, the documents that say too
// little to be worth a share of one, and answers with the rest.
//
// A channel-day that is one person joining, a file of twenty bytes: four
// hundred of them a night, forty to a call, filed three facts, and the
// calls are better spent on the ones with words in them.
//
// How much a document says is the larger of the size its source recorded
// and the text its passages hold, because neither measure on its own is
// one every document has. A commit is not a file and nothing ever stated
// a size for one, so a rule that read the size alone took every commit
// in an archive for empty -- one thousand eight hundred and seventy-four
// of them stamped read in a single minute, the only documents that carry
// an author and so the only ones an authorship map can be built from --
// and read is the one state a document must not reach without having
// been read, because nothing goes back for it. It happens the other way
// round as well: a file whose text nothing could extract has a size and
// no passages. Only a document that both measures call empty is set
// aside.
func (self *Agent) markTinyRead(ctx context.Context, run *Run, waiting []*models.AgentDocument) ([]*models.AgentDocument, map[string]int64) {
	documentIds := make([]string, 0, len(waiting))
	for _, document := range waiting {
		documentIds = append(documentIds, document.ID)
	}
	var characters map[string]int64
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		characters, err = tx.MeasureAgentDocuments(run.Agent.ID, documentIds)
		return err
	}); err != nil {
		// A measurement that did not happen is not evidence that
		// anything is empty. Reading them all costs calls; marking them
		// read on a query that failed costs the documents themselves.
		log.Warningf("cannot measure what is waiting to be read: %s", err)
		return waiting, map[string]int64{}
	}

	var tiny []string
	kept := waiting[:0]
	for _, document := range waiting {
		if max(document.Bytes, characters[document.ID]) < digestSmallest {
			tiny = append(tiny, document.ID)
			continue
		}
		kept = append(kept, document)
	}
	if len(tiny) > 0 {
		if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
			return tx.MarkAgentDocumentsDigested(tiny, time.Now())
		}); err != nil {
			log.Warningf("cannot mark the small ones as read: %s", err)
		}
	}
	return kept, characters
}

// digestBatch reads a handful of documents and files what they taught.
func (self *Agent) digestBatch(ctx context.Context, run *Run, documents []*models.AgentDocument, budget *dreamBudget, coarse bool, complete digestCompletion) (int, bool) {
	return self.digestShown(ctx, run, documents, nil, budget, coarse, complete)
}

// digestInParts reads a document too long for one call as its parts, in
// order, each in a call of its own that is shown where the part falls.
// It is marked read only with its last part: a night that stops partway
// leaves the whole document for a night that reads it all, rather than a
// document marked read whose end nobody saw.
func (self *Agent) digestInParts(ctx context.Context, run *Run, document *models.AgentDocument, budget *dreamBudget, complete digestCompletion) (int, bool) {
	parts := self.digestPartsOf(ctx, run, document)
	if len(parts) == 0 {
		return self.digestBatch(ctx, run, []*models.AgentDocument{document}, budget, false, complete)
	}
	total := 0
	for _, part := range parts {
		if ctx.Err() != nil || !budget.left() {
			return total, false
		}
		var completeWith digestCompletion
		if part.Number == part.Count {
			completeWith = complete
		}
		filed, answered := self.digestShown(ctx, run, []*models.AgentDocument{document}, map[string]*digestPart{document.ID: part}, budget, false, completeWith)
		total += filed
		if !answered {
			return total, false
		}
	}
	return total, true
}

// digestSmallestPart is the shortest part that is halved rather than
// given up on when the model's window cannot hold it.
const digestSmallestPart = 2000

// digestShown is digestBatch with the text of some documents given.
func (self *Agent) digestShown(ctx context.Context, run *Run, documents []*models.AgentDocument, parts map[string]*digestPart, budget *dreamBudget, coarse bool, complete digestCompletion) (int, bool) {
	ctx = withRecordingEvidence(ctx, documents)
	if complete != nil {
		originalComplete := complete
		complete = func(transaction db.Transaction, documents []*models.AgentDocument, filedCount int) error {
			if err := checkRecordingEvidence(ctx, transaction, run); err != nil {
				return err
			}
			return originalComplete(transaction, documents, filedCount)
		}
	}
	material := self.retrieveDigestParts(ctx, run, documents, parts, coarse)
	request, err := buildDigestRequest(run.Owner, KnowledgeLanguage(run.Agent, run.Owner), material, coarse)
	if err != nil {
		return 0, false
	}
	thinking, err := self.dreamThought(ctx, run, budget, fmt.Sprintf("Read %d documents", len(documents)), request.Prompt, true)
	if err != nil {
		// A batch the model's context cannot hold is cut in two and each
		// half read on its own. Twenty openings of twelve hundred runes
		// each are a few hundred tokens over a thirty-two thousand window
		// when the documents are written in Chinese, where a rune costs
		// far more tokens than an English one does, and ten halves of
		// such a batch all fit. Marking the whole batch read instead lost
		// two hundred and twenty documents in two nights, none of which
		// would ever have been read again.
		if llm.IsContextLengthError(err) && len(documents) > 1 {
			if thinking != nil {
				self.retitle(ctx, run, thinking.Conversation, fmt.Sprintf("Read %d documents: too long for the model, split in two", len(documents)))
			}
			return self.digestHalves(ctx, run, documents, budget, coarse, complete)
		}
		// A part too long for the model's window, as a part in a script
		// where a character costs several tokens is, is read as two
		// halves of itself: a part is not a document, and skipping one
		// would lose the middle of a conversation.
		if llm.IsContextLengthError(err) && len(documents) == 1 {
			if part := parts[documents[0].ID]; part != nil && utf8.RuneCountInString(part.Text) > digestSmallestPart {
				if thinking != nil {
					self.retitle(ctx, run, thinking.Conversation, fmt.Sprintf("Read part %d of %d: too long for the model, split in two", part.Number, part.Count))
				}
				runes := []rune(part.Text)
				first := &digestPart{Text: string(runes[:len(runes)/2]), Number: part.Number, Count: part.Count}
				second := &digestPart{Text: string(runes[len(runes)/2:]), Number: part.Number, Count: part.Count}
				filed, answered := self.digestShown(ctx, run, documents, map[string]*digestPart{documents[0].ID: first}, budget, coarse, nil)
				if !answered {
					return filed, false
				}
				more, answered := self.digestShown(ctx, run, documents, map[string]*digestPart{documents[0].ID: second}, budget, coarse, complete)
				return filed + more, answered
			}
		}
		// One document that on its own does not fit is not going to fit
		// next time either: it is marked read, and its run says why, so
		// the reading moves on rather than stopping at it every dream.
		if llm.IsContextLengthError(err) && thinking != nil {
			self.retitle(ctx, run, thinking.Conversation, fmt.Sprintf("Read %d documents: too long for the model, skipped", len(documents)))
			return 0, completeDigestWithoutFacts(ctx, run, documents, complete)
		}
		// Not read: a batch the model never answered is not marked as
		// read. Four thousand documents were, in ten minutes, while the
		// model was unreachable, and would never have been read again.
		log.Warningf("a dream's digest could not ask the model: %s", err)
		return 0, false
	}
	answer, err := self.parseDigestResponse(ctx, run, budget, thinking.Text)
	if err != nil && ctx.Err() != nil {
		// An answer cut off by the end of the reading's time is not one
		// the model garbled: counted as one, a batch cut off twice was let
		// go as read without a word of it filed.
		log.Infof("a dream's reading ran out of time in the middle of an answer about %d documents; they wait", len(documents))
		return 0, false
	}
	if err != nil {
		self.retitle(ctx, run, thinking.Conversation, fmt.Sprintf("Read %d documents, and the answer could not be read: %s", len(documents), cutRunes(errorprefix.ForPerson(err), 160)))
		return 0, self.givingUpOn(ctx, run, documents) && completeDigestWithoutFacts(ctx, run, documents, complete)
	}
	// Evidence points at the document rather than at a conversation:
	// these facts came from something read, not something said.
	// A document is not the person's words for what kind a fact may be or
	// what it may retract; only a note a source marked as theirs may ask
	// for its facts to be remembered.
	filed, err := self.fileWhatWasLearned(ctx, run, answer, nil, models.EvidenceDocument, request.Shown, func(transaction db.Transaction, filed whatWasFiled) error {
		if complete == nil {
			return nil
		}
		return complete(transaction, documents, filed.Filed)
	})
	if err != nil {
		// Leave the batch unread when fact filing fails. Page preparation
		// can have committed already, but the facts still need a retry.
		log.Warningf("cannot file what a dream's digest found: %s", err)
		return 0, false
	}
	// A reading that quoted words nobody wrote says so on its own row, so
	// the night's runs show how often the model invents rather than only
	// how much it filed.
	if checked := filed.Describe(); checked != "" {
		self.retitle(ctx, run, thinking.Conversation,
			fmt.Sprintf("Read %d documents, filed %d, %s", len(documents), filed.Filed, checked))
	}
	return filed.Filed, true
}

// markRead records that a batch's documents were read, so the reading
// does not come back to them.
// givingUpOn records that the night could not make sense of what came
// back about these documents, and says whether the batch should now count
// as read.
//
// It said yes always. A batch whose answer will not parse was marked read
// regardless, and the reasoning for that is sound as far as it goes: a
// batch that blocks blocks every night after it, and the documents behind
// it are never reached. What it left out is that the batch is then gone --
// read, by a night that read nothing of it, with nothing anywhere saying
// so and nothing to find it by.
//
// So the first time is remembered and the documents are left waiting,
// which costs them one more night and no more. The second time they are
// let go, because two is enough to say it is not the weather. Either way
// the count stays on the row, so what was given up on can be found:
//
//	metadata ? 'garbled'
func (self *Agent) givingUpOn(ctx context.Context, run *Run, documents []*models.AgentDocument) bool {
	ids := make([]string, 0, len(documents))
	for _, document := range documents {
		ids = append(ids, document.ID)
	}
	given := map[string]int{}
	if err := dreamBookkeeping(ctx, run, func(tx db.Transaction) error {
		found, err := tx.AgentDocumentsGivenUpOn(ids)
		if err != nil {
			return err
		}
		given = found
		return tx.MarkAgentDocumentsGarbled(ids, time.Now())
	}); err != nil {
		log.Warningf("cannot write down what the night could not read: %s", err)
		// Unwritten, so the count cannot be trusted to grow, so this must
		// not be the try that gives up: the batch waits.
		return false
	}
	// Given up on only where every one of them has been tried before. A
	// batch is read as a batch, so one document new to it is a batch that
	// has not had its second night.
	for _, id := range ids {
		if given[id] < 1 {
			log.Noticef("a dream could not read the answer about %d documents; they wait for one more night", len(ids))
			return false
		}
	}
	log.Warningf("a dream could not read the answer about %d documents a second time; they are marked read and can be found by metadata ? 'garbled'", len(ids))
	return true
}

func markRead(ctx context.Context, run *Run, documents []*models.AgentDocument) {
	ids := make([]string, 0, len(documents))
	for _, document := range documents {
		ids = append(ids, document.ID)
	}
	if err := dreamBookkeeping(ctx, run, func(tx db.Transaction) error {
		return tx.MarkAgentDocumentsDigested(ids, time.Now())
	}); err != nil {
		log.Warningf("cannot mark what was read: %s", err)
	}
}

// digestHalves reads a batch the model's context could not hold as two
// halves, and answers for the batch as a whole: what both halves filed,
// and answered only where both of them were.
//
// A half that was answered is marked read here, as it finishes, so that
// a half the model never answered leaves only itself for a night that
// answers: the batch as a whole is not marked read, and what was filed
// from the first half is not filed again.
func (self *Agent) digestHalves(ctx context.Context, run *Run, documents []*models.AgentDocument, budget *dreamBudget, coarse bool, complete digestCompletion) (int, bool) {
	middle := len(documents) / 2
	total := 0
	for _, half := range [][]*models.AgentDocument{documents[:middle], documents[middle:]} {
		// The night's deadline and its allowance are checked before each
		// half, as the reading checks them before each batch: a half the
		// night has no time or no tokens for is not read and not marked
		// read.
		if ctx.Err() != nil || !budget.left() {
			return total, false
		}
		filed, answered := self.digestBatch(ctx, run, half, budget, coarse, complete)
		total += filed
		if !answered {
			return total, false
		}
		if complete == nil {
			markRead(ctx, run, half)
		}
	}
	return total, true
}

// isPersonAuthor is whether an author is the mark a source gives the
// person.
func isPersonAuthor(author string) bool {
	return strings.EqualFold(strings.TrimSpace(author), computer.PersonAuthor)
}
