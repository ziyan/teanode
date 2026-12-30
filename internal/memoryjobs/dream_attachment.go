package memoryjobs

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

// What the night does about the pictures and files a record came with.
//
// A scan keeps an attachment's bytes and gives it no text, so nothing can
// read it and the reading is never offered it -- see the eligible clause
// in database_dream.go, which is there so that a night handed an empty
// document cannot learn nothing from it and mark it read. This is the
// phase that gives such a document its text, in two steps.
//
// The first step is a judgement made for nothing. On the archive this was
// written for there are fifty-three thousand of these files, forty-seven
// thousand of them pictures, and opening every one costs real money. So
// the model is shown what is free to know -- the name, the size, the kind
// of file, the channel and thread, and the words of the message the file
// arrived with -- and asked which are worth opening. A screenshot in a
// thread about something going wrong is; an avatar, a logo, a signature
// image or a meme in a social channel is not.
//
// The second step opens the ones it chose: the bytes come out of the
// store, go to the scan model as a picture, and what comes back becomes
// the document's text through the ordinary path. From there chunking, the
// vectors, the reading that turns documents into facts and the evidence a
// fact quotes all work unchanged, which is the whole reason the
// description is filed as text rather than kept somewhere of its own.
//
// Nothing here deletes anything, and nothing is marked read that was not.
// A file the night decided against keeps its bytes and carries the reason
// on its row, so a person who disagrees can read why and put it back.

// The bounds.
const (
	// attachmentBatch is how many files one call decides about. Larger
	// than a batch of documents because each is one line rather than
	// twelve hundred runes of an opening, and the decision is worth
	// making over a spread wide enough to compare within.
	attachmentBatch = 40
)

// DeclinedByDefault is what is recorded against a file the model was
// shown, had room to choose, and did not choose. It is written in the
// person's words rather than the model's because the model said nothing
// about this one; what it said was which others it wanted.
const DeclinedByDefault = "the agent looked at its name, size, kind and the words it came with, and judged it not worth opening"

// DreamAttachments decides which of the files a record came with are
// worth opening, and opens them.
//
// It counts nothing onto the night's row. What it opens is not read yet
// -- it has passages now, and the reading comes for it like any other
// document -- so counting it here would say twice that one thing was
// read. What it did is on its own runs, which the person can open.
func (self *Worker) DreamAttachments(ctx context.Context, run *DreamRun, budget *DreamBudget) {
	if ctx.Err() != nil || !budget.Left() {
		return
	}
	var waiting []*models.AgentDocument
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		waiting, err = tx.ListAgentAttachmentsToDecide(run.Agent.ID, 0)
		return err
	}); err != nil {
		log.Warningf("cannot list the files waiting for a decision: %s", err)
		return
	}
	if len(waiting) == 0 {
		return
	}

	// What no model here could look at is settled without asking one. A
	// video, an archive or a spreadsheet is not a picture, and buying a
	// judgement about whether it is worth opening something that cannot
	// be opened is the one kind of call that can never pay for itself.
	// The reason is recorded exactly as the model's own declines are, so
	// the row says why either way and a later build that can read such a
	// file can go back over them.
	var considered []*models.AgentDocument
	refusals := map[string][]string{}
	for _, document := range waiting {
		if reason := self.calls.Unopenable(document); reason != "" {
			refusals[reason] = append(refusals[reason], document.ID)
			continue
		}
		considered = append(considered, document)
	}
	for reason, documentIds := range refusals {
		DeclineAttachments(ctx, run, documentIds, reason)
	}

	for start := 0; start < len(considered); {
		if ctx.Err() != nil || !budget.Left() {
			return
		}
		end := min(start+attachmentBatch, len(considered))
		batch := considered[start:end]
		start = end

		chosen, answered := self.chooseAttachments(ctx, run, batch, budget)
		if !answered {
			// A model that did not answer has decided nothing, so nothing
			// is declined and nothing is opened: the same files are put
			// to a night that does answer. The phase stops at the first
			// silence rather than going on through the batches, because
			// every one of them would cost the same and fail the same
			// way.
			return
		}
		var declined []string
		for _, document := range batch {
			why, wanted := chosen[document.ID]
			if !wanted {
				declined = append(declined, document.ID)
				continue
			}
			// Chosen, with nothing left to open it with: left exactly as
			// it was, neither declined nor read. Tomorrow decides about
			// it again, which costs the decision twice and is the right
			// way round -- the alternative marks a file the night meant
			// to open as one it passed over.
			if ctx.Err() != nil || !budget.Left() {
				continue
			}
			run.ReadPicture(ctx, budget, document, why)
		}
		DeclineAttachments(ctx, run, declined, DeclinedByDefault)
	}
}

// chooseAttachments asks which of a batch are worth opening, and answers
// with the reason given for each, and whether the model answered at all.
func (self *Worker) chooseAttachments(ctx context.Context, run *DreamRun, documents []*models.AgentDocument, budget *DreamBudget) (map[string]string, bool) {
	// A decision model first, where one is configured: this is a question
	// with two answers about a line of text, which is the whole of what
	// such a model does, and it answers in well under a second without
	// spending a model's attention or writing a word. It says so when it
	// cannot, and then a model is asked exactly as before.
	if chosen, answered := self.decideAttachments(ctx, documents); answered {
		return chosen, true
	}

	var builder strings.Builder
	for _, document := range documents {
		builder.WriteString("[" + document.ID + "] " + self.calls.AttachmentLine(document) + "\n")
	}
	prompt, err := self.calls.Render("attachments.txt", map[string]any{
		"PersonName": self.calls.PersonName(run.Owner),
		"Count":      len(documents),
		"Items":      builder.String(),
	})
	if err != nil {
		return nil, false
	}
	thinking, err := run.Thought(ctx,
		budget, fmt.Sprintf("Looked at %d files", len(documents)), prompt, false)
	if err != nil {
		log.Warningf("a dream could not ask which files are worth opening: %s", err)
		return nil, false
	}
	// Answered in words rather than with the object, as the reading is:
	// the words hold the judgement, so they go to one more call with no
	// tools that has only to write it down.
	extracted, err := llm.ExtractJSON(thinking.Text)
	if err != nil && len(thinking.Text) > 200 && !self.calls.TextualToolCall(thinking.Text) {
		extracted, err = self.attachmentObjectFromWords(ctx, run, budget, thinking.Text)
	}
	if err != nil {
		run.Retitle(ctx, thinking.Conversation,
			fmt.Sprintf("Looked at %d files, and answered with no object", len(documents)))
		return nil, false
	}
	// A pointer, so that a list which is there and empty can be told from
	// one that is not there at all.
	//
	// They are opposite answers and they read the same to a decoder. An
	// object of {"open":[]} is the night having weighed the batch and
	// wanted none of it; {} or {"error":"..."} is the night having said
	// nothing about it. Both unmarshal without complaint into an empty
	// slice, so both used to come back as a decision -- and the caller
	// declines what was not chosen, and a declined file is passed over by
	// every night afterwards. A model that answered with an error object
	// could therefore retire a whole batch from the reading queue for
	// good, which is the one outcome nothing here is allowed to do by
	// accident.
	var answer struct {
		Open *[]struct {
			ID     string `json:"id"`
			Reason string `json:"reason"`
		} `json:"open"`
	}
	if err := json.Unmarshal([]byte(extracted), &answer); err != nil || answer.Open == nil {
		run.Retitle(ctx, thinking.Conversation,
			fmt.Sprintf("Looked at %d files, and answered with no object", len(documents)))
		return nil, false
	}
	// Only identifiers that were in the batch. A model that answers with
	// one it invented, or with one from the batch before, would otherwise
	// have a file opened that nobody was shown.
	shown := make(map[string]bool, len(documents))
	for _, document := range documents {
		shown[document.ID] = true
	}
	chosen := map[string]string{}
	for _, wanted := range *answer.Open {
		id := strings.TrimSpace(wanted.ID)
		if !shown[id] {
			continue
		}
		chosen[id] = strings.TrimSpace(wanted.Reason)
	}
	run.Retitle(ctx, thinking.Conversation,
		fmt.Sprintf("Looked at %d files and chose %d to open", len(documents), len(chosen)))
	return chosen, true
}

// attachmentObjectFromWords asks once more, with no tools, for the object
// a judgement given in words should have ended with.
func (self *Worker) attachmentObjectFromWords(ctx context.Context, run *DreamRun, budget *DreamBudget, words string) (string, error) {
	prompt, err := self.calls.Render("attachments_object.txt", map[string]any{
		"PersonName": self.calls.PersonName(run.Owner),
		"Reading":    self.calls.CutRunes(words, 12000),
	})
	if err != nil {
		return "", err
	}
	thinking, err := run.Thought(ctx, budget,
		"Wrote the object for a choice given in words", prompt, false)
	if err != nil {
		return "", err
	}
	return llm.ExtractJSON(thinking.Text)
}

// DeclineAttachments records that the night decided against opening these
// and why, so that no later night pays to decide again.
func DeclineAttachments(ctx context.Context, run *DreamRun, documentIds []string, reason string) {
	if len(documentIds) == 0 {
		return
	}
	if err := DreamBookkeeping(ctx, run, func(tx db.Transaction) error {
		return tx.MarkAgentDocumentsDeclined(documentIds, reason, time.Now())
	}); err != nil {
		log.Warningf("cannot record what a dream decided against opening: %s", err)
	}
}
