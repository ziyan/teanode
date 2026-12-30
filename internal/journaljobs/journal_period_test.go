package journaljobs

import (
	"github.com/ziyan/teanode/internal/models"
	"testing"
)

// A year's chapters are days of the year, in order, with a title.
func TestAYearsChaptersMustBeDaysOfTheYear(t *testing.T) {
	t.Parallel()
	input := &journalPeriodInput{Target: models.JournalTarget{PeriodKind: models.JournalPeriodYear, PeriodStart: "2026-01-01"}, Start: "2026-01-01", End: "2026-12-31", allowed: map[string]bool{}}
	answer := func(chapters ...models.JournalChapter) *journalPeriodAnswer {
		return &journalPeriodAnswer{Headline: "A year", Narrative: "A year of docks.", Chapters: chapters}
	}
	writing, err := checkJournalPeriodAnswer(answer(models.JournalChapter{FromDay: "2026-03-01", UntilDay: "2026-05-31", Title: "Spring", Detail: "The dock."}), input)
	if err != nil || len(writing.Chapters) != 1 || writing.Chapters[0].Title != "Spring" {
		t.Fatalf("a chapter inside the year: %v %+v", err, writing)
	}
	for name, chapter := range map[string]models.JournalChapter{
		"before the year": {FromDay: "2025-12-01", UntilDay: "2026-02-01", Title: "Winter"},
		"backwards":       {FromDay: "2026-05-01", UntilDay: "2026-03-01", Title: "Spring"},
		"not a day":       {FromDay: "spring", UntilDay: "2026-03-01", Title: "Spring"},
		"no title":        {FromDay: "2026-03-01", UntilDay: "2026-05-01"},
	} {
		if _, err := checkJournalPeriodAnswer(answer(chapter), input); err == nil {
			t.Errorf("a chapter %s was accepted", name)
		}
	}
	// A week has no chapters, whatever the model says.
	input.Target.PeriodKind = models.JournalPeriodWeek
	if writing, err := checkJournalPeriodAnswer(answer(models.JournalChapter{FromDay: "bad", Title: "x"}), input); err != nil || len(writing.Chapters) != 0 {
		t.Errorf("a week took chapters: %v %+v", err, writing)
	}
}
