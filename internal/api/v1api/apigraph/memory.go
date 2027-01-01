package apigraph

import (
	"context"

	memoryapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/memory"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializeMemory() {
	self.MemoryResolver = &memoryapi.MemoryResolver{
		Config:              self.config,
		AgentWorker:         self.agentWorker,
		RequireAgentPerson:  self.requireAgentPerson,
		RequireRecallPerson: self.requireRecallPerson,
		RequireCirclePerson: self.requireCirclePerson,
		Writing:             self.writing,
		AnswerInteraction:   self.answerInteraction,
		TellAboutShare:      self.tellAboutShare,
		NonNil:              nonNil,
		PersonYesterday:     personYesterday,
		AvatarURL:           avatarUrl,
	}
}

// writing is the transaction for a change the person is making, marked as
// theirs.
//
// It matters on every one of these: a page's history is only worth
// keeping if it can tell a sentence the person wrote from one a nightly
// run put there, and unmarked writes are recorded as the agent's.
func (self *graph) writing(ctx context.Context) db.Transaction {
	tx := self.transaction(ctx)
	tx.AsActor(models.ActorPerson)
	return tx
}

type (
	AgentAttachmentFile                     = contracts.AgentAttachmentFile
	AgentGraphIndexArguments                = memoryapi.AgentGraphIndexArguments
	AgentGraphPageArguments                 = memoryapi.AgentGraphPageArguments
	AgentGraphPageReadArguments             = memoryapi.AgentGraphPageReadArguments
	AgentGraphChildrenArguments             = memoryapi.AgentGraphChildrenArguments
	AgentGraphChild                         = memoryapi.AgentGraphChild
	AgentGraphChildrenResult                = memoryapi.AgentGraphChildrenResult
	AgentGraphNeighbour                     = memoryapi.AgentGraphNeighbour
	AgentGraphNeighboursResult              = memoryapi.AgentGraphNeighboursResult
	SearchAgentGraphArguments               = memoryapi.SearchAgentGraphArguments
	RecallAgentMemoryArguments              = memoryapi.RecallAgentMemoryArguments
	SurveyAgentMemoryArguments              = memoryapi.SurveyAgentMemoryArguments
	ListAgentLearnedArguments               = memoryapi.ListAgentLearnedArguments
	ListAgentPageHistoryArguments           = memoryapi.ListAgentPageHistoryArguments
	ListAgentDreamsArguments                = memoryapi.ListAgentDreamsArguments
	SaveAgentNodeArguments                  = memoryapi.SaveAgentNodeArguments
	MergeAgentNodesArguments                = memoryapi.MergeAgentNodesArguments
	MoveAgentNodeArguments                  = memoryapi.MoveAgentNodeArguments
	DreamAgentNowArguments                  = memoryapi.DreamAgentNowArguments
	RewriteAgentOverviewArguments           = memoryapi.RewriteAgentOverviewArguments
	EvaluateAgentAnswerArguments            = memoryapi.EvaluateAgentAnswerArguments
	AgentAnswerEvaluation                   = memoryapi.AgentAnswerEvaluation
	LinkAgentNodesArguments                 = memoryapi.LinkAgentNodesArguments
	DeleteAgentNodeArguments                = memoryapi.DeleteAgentNodeArguments
	SaveAgentFactArguments                  = memoryapi.SaveAgentFactArguments
	MoveAgentFactArguments                  = memoryapi.MoveAgentFactArguments
	DeleteAgentFactArguments                = memoryapi.DeleteAgentFactArguments
	SetMyContactArguments                   = memoryapi.SetMyContactArguments
	AgentPageRevision                       = memoryapi.AgentPageRevision
	AgentGraphPageResult                    = memoryapi.AgentGraphPageResult
	AgentGraphSearchResult                  = memoryapi.AgentGraphSearchResult
	RecallAgentMemoryResult                 = memoryapi.RecallAgentMemoryResult
	JudgeAgentRetrievalPlanArguments        = memoryapi.JudgeAgentRetrievalPlanArguments
	AgentJudgedPlanView                     = memoryapi.AgentJudgedPlanView
	AgentOverviewStateView                  = memoryapi.AgentOverviewStateView
	AgentSurveyView                         = memoryapi.AgentSurveyView
	AgentFoldedFact                         = memoryapi.AgentFoldedFact
	AgentCitedAttachmentsArguments          = memoryapi.AgentCitedAttachmentsArguments
	AgentCitedAttachment                    = memoryapi.AgentCitedAttachment
	AgentDreamState                         = memoryapi.AgentDreamState
	AgentMemoryQuery                        = memoryapi.AgentMemoryQuery
	AgentMemoryMutation                     = memoryapi.AgentMemoryMutation
	ListAgentMemoriesArguments              = memoryapi.ListAgentMemoriesArguments
	ListAgentCorrectionsArguments           = memoryapi.ListAgentCorrectionsArguments
	SaveAgentMemoryArguments                = memoryapi.SaveAgentMemoryArguments
	DeleteAgentMemoryArguments              = memoryapi.DeleteAgentMemoryArguments
	AnswerAgentQuestionArguments            = memoryapi.AnswerAgentQuestionArguments
	AgentRecordLinkQuery                    = memoryapi.AgentRecordLinkQuery
	AgentRecordLinkMutation                 = memoryapi.AgentRecordLinkMutation
	ListAgentRecordLinksArguments           = memoryapi.ListAgentRecordLinksArguments
	ReadRecordMemoryLinksArguments          = memoryapi.ReadRecordMemoryLinksArguments
	LinkAgentRecordArguments                = memoryapi.LinkAgentRecordArguments
	UnlinkAgentRecordArguments              = memoryapi.UnlinkAgentRecordArguments
	ConfirmAgentRecordArguments             = memoryapi.ConfirmAgentRecordArguments
	SetAgentNodeContactArguments            = memoryapi.SetAgentNodeContactArguments
	AgentRecordLinkView                     = memoryapi.AgentRecordLinkView
	AgentRecordLinksResult                  = memoryapi.AgentRecordLinksResult
	AgentEvidenceRecordView                 = memoryapi.AgentEvidenceRecordView
	AgentEvaluationQuery                    = memoryapi.AgentEvaluationQuery
	AgentEvaluationMutation                 = memoryapi.AgentEvaluationMutation
	ListAgentEvaluationRunsArguments        = memoryapi.ListAgentEvaluationRunsArguments
	ListAgentEvaluationAnswersArguments     = memoryapi.ListAgentEvaluationAnswersArguments
	ListAgentEvaluationQuestionsArguments   = memoryapi.ListAgentEvaluationQuestionsArguments
	UpdateAgentEvaluationQuestionArguments  = memoryapi.UpdateAgentEvaluationQuestionArguments
	ImportAgentEvaluationQuestionsArguments = memoryapi.ImportAgentEvaluationQuestionsArguments
	ImportedEvaluationQuestion              = memoryapi.ImportedEvaluationQuestion
	AgentPageShareQuery                     = memoryapi.AgentPageShareQuery
	AgentPageShareMutation                  = memoryapi.AgentPageShareMutation
	AgentPageShareView                      = memoryapi.AgentPageShareView
	SharedAgentPageRootView                 = memoryapi.SharedAgentPageRootView
	SharedAgentPageHitView                  = memoryapi.SharedAgentPageHitView
	SharedAgentPageView                     = memoryapi.SharedAgentPageView
	AgentPageSharePreviewView               = memoryapi.AgentPageSharePreviewView
	PreviewAgentPageShareArguments          = memoryapi.PreviewAgentPageShareArguments
	SearchSharedAgentPagesArguments         = memoryapi.SearchSharedAgentPagesArguments
	SharedAgentPageSearchView               = memoryapi.SharedAgentPageSearchView
	ReadSharedAgentPageArguments            = memoryapi.ReadSharedAgentPageArguments
	ShareAgentPageArguments                 = memoryapi.ShareAgentPageArguments
	UnshareAgentPageArguments               = memoryapi.UnshareAgentPageArguments
)
