package contracts

import "github.com/ziyan/teanode/internal/models"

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
