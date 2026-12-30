package memoryjobs

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/models"
)

// A night that could not ask says so, rather than saying nothing was
// missing.
//
// Every way of failing used to come back as answered, on the reasoning
// that reporting every question as a gap is worse than reporting none.
// Both are wrong about the same thing: a question the night never really
// put to the graph is neither answered nor a gap, and a night whose model
// was unreachable read as a night with nothing missing.
func TestAFailedRehearsalIsUnknownAndNotAGap(t *testing.T) {
	t.Parallel()
	for _, each := range []struct {
		name  string
		said  string
		shown int
		want  RehearsalOutcome
	}{
		{"an answer that is not an object", "I had a look and they mostly do", 5, RehearsalUnknown},
		{"a no is the graph having been asked and having nothing", `{"answered": false}`, 5, RehearsalGap},
		// Read into a plain bool this was false when absent, so any
		// object that was not the one asked for -- a tool call written
		// out, an object of the model's own design, an error the
		// provider wrapped in JSON -- passed for the model having
		// looked and found nothing, and a gap the graph never had went
		// in front of the person.
		{"an object that never says whether it answered", `{"result": "not really"}`, 5, RehearsalUnknown},
		{"and neither does the tool call a model writes instead", `{"name": "memory", "input": {"op": "search"}}`, 5, RehearsalUnknown},
		{"a yes naming the note it came from", `{"answered": true, "facts": [2]}`, 5, rehearsalAnswered},
		{"a yes that can point at nothing", `{"answered": true, "facts": []}`, 5, RehearsalUnknown},
		{"a yes naming a note it was not shown", `{"answered": true, "facts": [9]}`, 5, RehearsalUnknown},
		{"and a number nobody counts from", `{"answered": true, "facts": [0]}`, 5, RehearsalUnknown},
	} {
		if got := rehearsalVerdict(each.said, each.shown); got != each.want {
			t.Errorf("%s: got %d, want %d", each.name, got, each.want)
		}
	}
}

// A night that has spent its allowance stops asking, and what it did not
// ask about is unknown rather than answered. The judge is a model call
// like any other and the budget is what keeps a night from eating the
// day.
func TestRehearsalWithNothingLeftToSpendIsUnknown(t *testing.T) {
	t.Parallel()
	worker := &Worker{}
	spent := &DreamBudget{allowed: 1000, spent: 1000}
	facts := []*models.AgentFact{{Text: "the portal is the site customers log in to"}}
	if got := worker.factsAnswer(context.Background(), &DreamRun{}, spent, "what is the portal?", facts); got != RehearsalUnknown {
		t.Fatalf("a question nothing was spent on is unknown, not %d", got)
	}
}
