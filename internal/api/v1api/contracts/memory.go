package contracts

import (
	"time"

	"github.com/ziyan/teanode/internal/models"
)

// RecalledAgentPage is one page of that, with the facts recall would have
// put in front of the model from it.
type RecalledAgentPage struct {
	Path string `json:"path"`
	// Summary is the page's opening as recall carried it, or empty where
	// it carried none.
	Summary string `json:"summary" graphapi:"nullable"`
	// Overview is the section of the page's overview recall carried, its
	// heading included, or empty where it carried none.
	Overview string               `json:"overview" graphapi:"nullable"`
	Facts    []*RecalledAgentFact `json:"facts"`
}

// RecalledAgentFact is a fact as the page cites it: its number and what
// it says. Enough to grade a question on, and not the whole row, because
// what is being asked is what the model was told.
type RecalledAgentFact struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
}

// AgentLearnedFact is a fact with the path of the page it is on, which is
// what a reader needs and the fact itself does not carry.
type AgentLearnedFact struct {
	Fact *models.AgentFact `json:"fact"`
	Path string            `json:"path"`
	Name string            `json:"name"`
}

// AgentAttachmentFile is one picture or file a record came with, as a
// person sees it rather than as it is stored.
//
// One type for both places a person meets these -- the evidence under a
// fact, and the list of what the night decided against -- because they
// are the same file and a reader should not have to learn it twice.
type AgentAttachmentFile struct {
	DocumentID string `json:"documentId"`

	// Name is what the file was called where it came from, and
	// ContentType what sort of file it is, which is what decides whether
	// it is shown or offered to be saved.
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Bytes       int64  `json:"bytes"`

	// Channel and Thread are where it was posted, from the record it
	// arrived with: the two things that tell one screenshot from the
	// fifty thousand beside it.
	Channel string `json:"channel"`
	Thread  string `json:"thread"`

	// Path is where the bytes are served from, ready to put in an
	// address. Empty for a document whose bytes were never kept, which is
	// how a reader knows there is nothing to open.
	Path string `json:"path"`

	// Declined is why the night decided against opening it, and empty
	// where it did not.
	Declined string `json:"declined"`

	HappenedAt *time.Time `json:"happenedAt"`
}
