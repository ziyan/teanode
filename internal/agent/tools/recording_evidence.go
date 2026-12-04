package tools

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// RecordingEvidenceObserver holds unattended turns to lookups after trusted evidence is shown.
type RecordingEvidenceObserver interface{ ObserveRecordingEvidence() }

// MarkRecordingEvidence signals trusted recording provenance without parsing model text.
func MarkRecordingEvidence(run Run) {
	if observer, canObserve := run.(RecordingEvidenceObserver); canObserve {
		observer.ObserveRecordingEvidence()
	}
}

// WithRecordingDocumentEvidence checks owned provenance before a document result is shown.
func WithRecordingDocumentEvidence(ctx context.Context, run Run, result *Result, documentIds []string) (*Result, error) {
	evidence := make([]models.Evidence, 0, len(documentIds))
	for _, documentId := range documentIds {
		evidence = append(evidence, models.Evidence{Kind: models.EvidenceDocument, ID: documentId})
	}
	return WithRecordingMemoryEvidence(ctx, run, result, nil, nil, evidence)
}

// WithRecordingMemoryEvidence follows owned facts and overview citations.
func WithRecordingMemoryEvidence(ctx context.Context, run Run, result *Result, nodes []*models.AgentNode, facts []*models.AgentFact, evidence []models.Evidence) (*Result, error) {
	guard, isGuarded := run.(interface{ GuardRecordingEvidence() bool })
	if !isGuarded || !guard.GuardRecordingEvidence() {
		return result, nil
	}
	pending := append([]models.Evidence{}, evidence...)
	for _, node := range nodes {
		if node != nil {
			pending = append(pending, models.Evidence{Kind: models.EvidenceMemory, ID: node.ID})
		}
	}
	for _, fact := range facts {
		if fact != nil {
			pending = append(pending, fact.Evidence...)
		}
	}
	if len(pending) == 0 {
		return result, nil
	}
	hasRecordingEvidence := false
	err := run.Database().TransactionContext(ctx, func(transaction db.Transaction) error {
		var err error
		hasRecordingEvidence, err = RecordingEvidenceOf(transaction, run.Agent().ID, pending)
		return err
	})
	result.HasRecordingEvidence = result.HasRecordingEvidence || hasRecordingEvidence || err != nil
	if result.HasRecordingEvidence {
		MarkRecordingEvidence(run)
	}
	return result, err
}

// WithRecordingRevisionEvidence preserves provenance from retained history after a fact is deleted.
func WithRecordingRevisionEvidence(ctx context.Context, run Run, result *Result, node *models.AgentNode, revisions []*models.AgentRevision) (*Result, error) {
	guard, isGuarded := run.(interface{ GuardRecordingEvidence() bool })
	if !isGuarded || !guard.GuardRecordingEvidence() {
		return result, nil
	}
	var evidence []models.Evidence
	for _, revision := range revisions {
		for _, snapshot := range []map[string]any{revision.Before, revision.After} {
			for _, key := range []string{"evidence", "overviewEvidence"} {
				stored, hasEvidence := snapshot[key]
				if !hasEvidence {
					continue
				}
				encoded, err := json.Marshal(stored)
				if err != nil {
					result.HasRecordingEvidence = true
					MarkRecordingEvidence(run)
					return result, err
				}
				var citations []models.Evidence
				if err := json.Unmarshal(encoded, &citations); err != nil {
					result.HasRecordingEvidence = true
					MarkRecordingEvidence(run)
					return result, err
				}
				evidence = append(evidence, citations...)
			}
		}
	}
	return WithRecordingMemoryEvidence(ctx, run, result, []*models.AgentNode{node}, nil, evidence)
}

// recordingEvidenceChunkSize is how many ids one lookup carries. PostgreSQL
// refuses a statement with more than 65535 parameters, and a page can be
// cited by any number of facts.
const recordingEvidenceChunkSize = 5000

// recordingEvidenceChunks splits ids into lists a single query may carry.
func recordingEvidenceChunks(ids []string) [][]string {
	var chunks [][]string
	for len(ids) > recordingEvidenceChunkSize {
		chunks = append(chunks, ids[:recordingEvidenceChunkSize])
		ids = ids[recordingEvidenceChunkSize:]
	}
	if len(ids) > 0 {
		chunks = append(chunks, ids)
	}
	return chunks
}

// RecordingEvidenceOf says whether evidence rests on recorded words, by
// following each citation to the document or the page it names and, for a
// page, to whatever its facts and overview cite in turn.
//
// A citation whose origin cannot be established -- a document since
// deleted or replaced, another agent's, a page that is gone -- counts as
// recorded: the turn is held to lookups, as it is after it sees a
// recording, and still sees what it looked up. Refusing the lookup
// instead would leave a dream unable to read any page that cites one
// deleted document, since such a citation can never be resolved.
// Only a failed read of the database is an error.
//
// Every citation is followed, however many: documents and pages are read
// a wave at a time, in chunks that stay under the database's limit on the
// parameters of one statement, and each is read once.
func RecordingEvidenceOf(transaction db.Transaction, agentId string, evidence []models.Evidence) (bool, error) {
	visited := map[string]bool{}
	sources := map[string]*models.AgentKnowledgeSource{}
	pending := evidence
	for len(pending) > 0 {
		var documentIds, memoryIds []string
		for _, citation := range pending {
			// A passage of a recording is recorded words by definition.
			if citation.Kind == models.EvidenceRecordingPassage {
				return true, nil
			}
			if citation.Kind != models.EvidenceDocument && citation.Kind != models.EvidenceMemory {
				continue
			}
			evidenceId := strings.Split(strings.Trim(citation.ID, "[]"), "#")[0]
			key := string(citation.Kind) + ":" + evidenceId
			if visited[key] {
				continue
			}
			visited[key] = true
			if citation.Kind == models.EvidenceDocument {
				documentIds = append(documentIds, evidenceId)
			} else {
				memoryIds = append(memoryIds, evidenceId)
			}
		}
		pending = nil
		if len(documentIds) > 0 {
			var documents []*models.AgentDocument
			for _, chunk := range recordingEvidenceChunks(documentIds) {
				found, err := transaction.GetAgentDocuments(agentId, chunk)
				if err != nil {
					return true, err
				}
				documents = append(documents, found...)
			}
			if len(documents) < len(documentIds) {
				return true, nil
			}
			for _, document := range documents {
				if isRecording, _ := document.Metadata["isUntrustedRecording"].(bool); isRecording {
					return true, nil
				}
				if document.SourceID == "" {
					continue
				}
				source, isRead := sources[document.SourceID]
				if !isRead {
					var err error
					source, err = transaction.GetAgentSource(agentId, document.SourceID)
					if err != nil {
						return true, err
					}
					sources[document.SourceID] = source
				}
				if source == nil || source.Kind == models.SourceRecording {
					return true, nil
				}
			}
		}
		if len(memoryIds) > 0 {
			// A memory citation names a fact or a page.
			var facts []*models.AgentFact
			for _, chunk := range recordingEvidenceChunks(memoryIds) {
				found, err := transaction.GetAgentFacts(agentId, chunk)
				if err != nil {
					return true, err
				}
				facts = append(facts, found...)
			}
			isFact := map[string]bool{}
			for _, fact := range facts {
				isFact[fact.ID] = true
				pending = append(pending, fact.Evidence...)
			}
			var pageIds []string
			for _, memoryId := range memoryIds {
				if !isFact[memoryId] {
					pageIds = append(pageIds, memoryId)
				}
			}
			if len(pageIds) > 0 {
				var nodes []*models.AgentNode
				for _, chunk := range recordingEvidenceChunks(pageIds) {
					found, err := transaction.GetAgentNodes(agentId, chunk)
					if err != nil {
						return true, err
					}
					nodes = append(nodes, found...)
				}
				if len(nodes) < len(pageIds) {
					return true, nil
				}
				for _, node := range nodes {
					pending = append(pending, node.OverviewEvidence...)
				}
				for _, chunk := range recordingEvidenceChunks(pageIds) {
					citations, err := transaction.ListAgentFactEvidenceOn(agentId, chunk)
					if err != nil {
						return true, err
					}
					pending = append(pending, citations...)
				}
			}
		}
	}
	return false, nil
}
