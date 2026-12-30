package journaljobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// The journal job: what a person asked for on their journal and wants soon,
// not at the next dream. The API stores the request (a touch-up, a correction,
// "write it again") and queues one job for the person; this makes what is
// waiting.
//
// A touch-up is the person's own words, made again from the original with what
// they asked for. A narrative is written like a dream writes it, from the
// same input and with the same checks. Both are counted against the person's
// budget like any other job.

const (
	// Longest bounds one run of the job, which looks again for what
	// was asked for while it worked, until nothing it has not tried is
	// waiting.
	Longest = 30 * time.Minute
)

// WriteRequested is the handler for a journal job.
func (self *Worker) WriteRequested(ctx context.Context, run *Run) error {
	if !self.jobs.CanWrite() {
		return nil
	}
	userId := run.Owner.ID
	var permissions *models.EffectivePermissions
	if err := run.Database().TransactionContext(ctx, func(transaction db.Transaction) (err error) {
		permissions, err = transaction.EffectivePermissions(userId)
		return err
	}); err != nil {
		return err
	}
	if !permissions.Has(models.PermissionJournalUse) {
		return nil
	}

	// A touch-up the model answered nothing for stays waiting, and a
	// narrative is written once: neither is tried again in every round, so
	// the job ends when what is left has been tried.
	unmade := map[string]bool{}
	attempted := map[string]bool{}
	for {
		var touchUps, narratives []models.JournalTarget
		if err := run.Database().TransactionContext(ctx, func(transaction db.Transaction) (err error) {
			if touchUps, err = transaction.ListJournalTouchUpsWaiting(userId); err != nil {
				return err
			}
			narratives, err = transaction.ListJournalNarrativesWaiting(userId)
			return err
		}); err != nil {
			return err
		}
		var touchUpsToMake []models.JournalTarget
		for _, target := range touchUps {
			if !unmade[journalTargetKey(target)] {
				touchUpsToMake = append(touchUpsToMake, target)
			}
		}
		var narrativesToWrite []models.JournalTarget
		for _, target := range narratives {
			if !attempted[journalTargetKey(target)] {
				narrativesToWrite = append(narrativesToWrite, target)
			}
		}
		if len(touchUpsToMake) == 0 && len(narrativesToWrite) == 0 {
			return nil
		}
		for _, target := range touchUpsToMake {
			isMade, err := self.TouchUpWords(ctx, run, target)
			if err != nil {
				return err
			}
			if !isMade {
				unmade[journalTargetKey(target)] = true
			}
		}
		for _, target := range narrativesToWrite {
			attempted[journalTargetKey(target)] = true
			if err := self.writeRequestedJournalNarrative(ctx, run, target); err != nil {
				return err
			}
		}
	}
}

func journalTargetKey(target models.JournalTarget) string {
	if target.IsPeriod() {
		return string(target.PeriodKind) + "|" + target.PeriodStart
	}
	return "day|" + target.Day
}

// writeRequestedJournalNarrative writes a day or a period the person asked
// for.
func (self *Worker) writeRequestedJournalNarrative(ctx context.Context, run *Run, target models.JournalTarget) error {
	ask := func(ctx context.Context, title, prompt string) (string, error) {
		return run.Ask(ctx, title, prompt, config.AgentWorkSynthesize)
	}
	counts := &Counts{}
	if target.IsPeriod() {
		return self.WritePeriod(ctx, run, target, true, ask, counts)
	}
	return self.WriteDay(ctx, run, target.Day, true, ask, counts)
}

// TouchUpWords makes the touched-up text of a day's words or a
// period's looking back from the original, and stores it with the digest of
// the original and what was asked for. A text changed again while it was
// being made is found stale by that digest and made again.
func (self *Worker) TouchUpWords(ctx context.Context, run *Run, target models.JournalTarget) (bool, error) {
	var original, how, subject string
	if err := run.Database().TransactionContext(ctx, func(transaction db.Transaction) error {
		if target.IsPeriod() {
			row, err := transaction.GetJournalPeriod(run.Owner.ID, target.PeriodKind, target.PeriodStart)
			if err != nil {
				return err
			}
			if row.TouchedUpLookingBack == nil {
				return nil
			}
			original, how = row.LookingBack, row.TouchUpHow
			subject = fmt.Sprintf("the %s starting %s", target.PeriodKind, target.PeriodStart)
			return nil
		}
		row, err := transaction.GetJournalDay(run.Owner.ID, target.Day)
		if err != nil {
			return err
		}
		if row.TouchedUpWords == nil {
			return nil
		}
		original, how = row.Words, row.TouchUpHow
		subject = "the day " + target.Day
		return nil
	}); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	// Touching up was turned off meanwhile, or there is nothing to touch up.
	if strings.TrimSpace(original) == "" || subject == "" {
		return false, nil
	}
	prompt, err := self.prompts.Render("journal_touch_up.txt", map[string]any{
		"PersonName": self.prompts.PersonName(run.Owner),
		"Subject":    subject,
		"How":        self.fencedIfAny(strings.TrimSpace(how)),
		"Original":   self.prompts.Fence(original),
	})
	if err != nil {
		return false, err
	}
	said, err := run.Ask(ctx, "Touched up the words of "+subject, prompt, config.AgentWorkSummarize)
	if err != nil {
		return false, err
	}
	touchedUp := CleanTouchedUpWords(said)
	if touchedUp == "" {
		log.Warningf("the model touched up %s with nothing for agent %q", subject, run.Agent.ID)
		return false, nil
	}
	isStored := false
	err = run.Database().TransactionContext(ctx, func(transaction db.Transaction) (err error) {
		isStored, err = transaction.PutJournalTouchedUp(run.Owner.ID, target, touchedUp, models.JournalWordsDigest(original, how))
		return err
	})
	return isStored, err
}

func (self *Worker) fencedIfAny(text string) string {
	if text == "" {
		return ""
	}
	return self.prompts.Fence(text)
}

// CleanTouchedUpWords is what a model answered for a touch-up, as the text
// to keep: without the Markdown code fence a model sometimes wraps an answer
// in.
func CleanTouchedUpWords(said string) string {
	text := strings.TrimSpace(said)
	if strings.HasPrefix(text, "```") && strings.HasSuffix(text, "```") && len(text) >= 6 {
		inside := strings.TrimSuffix(strings.TrimPrefix(text, "```"), "```")
		if _, rest, isFenceLine := strings.Cut(inside, "\n"); isFenceLine && !strings.Contains(strings.SplitN(inside, "\n", 2)[0], " ") {
			inside = rest
		}
		text = strings.TrimSpace(inside)
	}
	return text
}
