package agent

import (
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
)

func finishDeadJob(tx db.Transaction, run *Run, finishedAt time.Time) error {
	switch run.Job.Kind {
	case models.AgentJobDescribePhoto:
		return tx.ClearPhotoDescriptionRequest(run.Owner.ID, run.Job.SubjectID)
	case models.AgentJobAnswerLater:
		return finishDeadAnswerLater(tx, run)
	case models.AgentJobJournal:
		return finishDeadJournal(tx, run, finishedAt)
	}
	return nil
}

func finishDeadAnswerLater(tx db.Transaction, run *Run) error {
	conversation, err := tx.LockAgentConversation(run.Job.SubjectID)
	if err != nil || conversation == nil || conversation.AgentID != run.Agent.ID || conversation.ArchivedAt != nil {
		return err
	}
	if conversation.Kind != models.AgentConversationMain && conversation.Kind != models.AgentConversationNamed {
		return nil
	}
	live, err := tx.ListLiveAgentTurns(conversation.ID, time.Now().Add(-turnStaleAfter))
	if err != nil || len(live) > 0 {
		return err
	}
	waiting, err := findWaitingAnswer(tx, conversation)
	if err != nil || waiting == nil || waiting.askedAt.After(run.Job.CreatedAt) {
		return err
	}
	phrase := push.Phrase{
		English:  "I couldn’t get back to your question. Please ask again.",
		Chinese:  "我没能回来回答你的问题，请再问一次。",
		Japanese: "先ほどの質問にお答えできませんでした。もう一度質問してください。",
	}
	_, err = tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: "assistant", Content: phrase.In(push.PhoneLanguage(Language(run.Agent, run.Owner)))})
	return err
}

func finishDeadJournal(tx db.Transaction, run *Run, finishedAt time.Time) error {
	if run.Job.ClaimedAt == nil {
		return nil
	}
	phrase := push.Phrase{
		English:  "I couldn’t finish writing this. Please try again.",
		Chinese:  "我没能写完，请重试。",
		Japanese: "書き終えられませんでした。もう一度お試しください。",
	}
	hasNewerRequests, err := tx.FailJournalRequests(run.Owner.ID, *run.Job.ClaimedAt, finishedAt, phrase.In(push.PhoneLanguage(Language(run.Agent, run.Owner))))
	if err != nil || !hasNewerRequests {
		return err
	}
	// Requests made during the last attempt shared the running job.
	_, err = tx.EnqueueAgentJob(&models.AgentJob{AgentID: run.Agent.ID, Kind: models.AgentJobJournal, SubjectID: run.Owner.ID})
	return err
}
