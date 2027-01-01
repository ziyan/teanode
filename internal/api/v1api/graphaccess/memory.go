package graphaccess

import (
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// RecordLinkPageMost is the most one ListAgentRecordLinks answers with.
const RecordLinkPageMost = 200

// FactsWithPaths gives each fact the path of the page it sits on: what a
// reader needs to make sense of it, and what the fact itself does not
// carry.
func FactsWithPaths(tx db.Transaction, agentId string, facts []*models.AgentFact) ([]*contracts.AgentLearnedFact, error) {
	rows := make([]*contracts.AgentLearnedFact, 0, len(facts))
	if len(facts) == 0 {
		return rows, nil
	}
	ids := make([]string, 0, len(facts))
	for _, fact := range facts {
		ids = append(ids, fact.NodeID)
	}
	nodes, err := tx.GetAgentNodes(agentId, ids)
	if err != nil {
		return nil, err
	}
	byId := make(map[string]*models.AgentNode, len(nodes))
	for _, node := range nodes {
		byId[node.ID] = node
	}
	for _, fact := range facts {
		row := &contracts.AgentLearnedFact{Fact: fact}
		if node := byId[fact.NodeID]; node != nil {
			row.Path = node.Path
			row.Name = node.Name
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// AttachmentFileOf is one attachment document as a person sees it.
func AttachmentFileOf(document *models.AgentDocument) *contracts.AgentAttachmentFile {
	file := &contracts.AgentAttachmentFile{
		DocumentID:  document.ID,
		Name:        document.Cite(),
		ContentType: document.ContentType(),
		Bytes:       document.Bytes,
		Channel:     document.Channel(),
		Thread:      document.Thread(),
		Declined:    document.Declined(),
		HappenedAt:  document.HappenedAt,
	}
	// An address only where there are bytes behind it: a document filed
	// while the person's machine was busy has no key until the next pass
	// of its source fills one in, and a link to nothing is worse than no
	// link.
	if document.StorageKey != "" {
		file.Path = api.AgentDocumentFilePath(document.ID)
	}
	return file
}
