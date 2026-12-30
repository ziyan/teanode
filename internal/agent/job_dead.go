package agent

import (
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
	"github.com/ziyan/teanode/internal/util/security"
)

func finishDeadJob(tx db.Transaction, run *Run, finishedAt time.Time) (*models.AgentMessage, error) {
	switch run.Job.Kind {
	case models.AgentJobDescribePhoto:
		return nil, tx.ClearPhotoDescriptionRequest(run.Owner.ID, run.Job.SubjectID)
	case models.AgentJobAnswerLater:
		return finishDeadAnswerLater(tx, run)
	case models.AgentJobJournal:
		return nil, finishDeadJournal(tx, run, finishedAt)
	}
	return nil, nil
}

func finishDeadAnswerLater(tx db.Transaction, run *Run) (*models.AgentMessage, error) {
	conversation, err := tx.LockAgentConversation(run.Job.SubjectID)
	if err != nil || conversation == nil || conversation.AgentID != run.Agent.ID || conversation.ArchivedAt != nil {
		return nil, err
	}
	if conversation.Kind != models.AgentConversationMain && conversation.Kind != models.AgentConversationNamed {
		return nil, nil
	}
	live, err := tx.ListLiveAgentTurns(conversation.ID, time.Now().Add(-turnStaleAfter))
	if err != nil || len(live) > 0 {
		return nil, err
	}
	waiting, err := findWaitingAnswer(tx, conversation)
	if err != nil || waiting == nil || waiting.askedAt.After(run.Job.CreatedAt) {
		return nil, err
	}
	phrase := push.Phrase{
		English:  "I couldn’t get back to your question. Please ask again.",
		Chinese:  "我没能回来回答你的问题，请再问一次。",
		Japanese: "先ほどの質問にお答えできませんでした。もう一度質問してください。",
	}
	return tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: "assistant", Content: phrase.In(push.PhoneLanguage(Language(run.Agent, run.Owner)))})
}

// Publish only the committed line. No new question started this run.
func (self *Agent) publishDeadAnswerLater(reply *models.AgentMessage) {
	runId := security.NewULID()
	for sequence, event := range []Event{
		{Kind: EventMessage, Text: reply.Content},
		{Kind: EventDone},
	} {
		event.RunID, event.ConversationID, event.Sequence, event.At = runId, reply.ConversationID, sequence, reply.CreatedAt
		self.publish(event, true)
	}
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
