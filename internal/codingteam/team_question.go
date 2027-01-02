package codingteam

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// codingQuestionNotification is the kind of a phone's notification that a
// project has a new question: the app opens the project.
const codingQuestionNotification = "coding_question"

// codingAnswerKept is how long an answer that cannot be typed into a session
// yet is tried again.
const codingAnswerKept = 3 * 24 * time.Hour

// CodingQuestionAsk is a question to put to the person.
type CodingQuestionAsk struct {
	CodingSessionID string
	// ProjectSaid names the project; empty is the asking session's own.
	ProjectSaid string
	// ComputerName and PaneID are the session that asks, empty when it is
	// somebody else, whose name AskerName then is.
	ComputerName string
	PaneID       string
	AskerName    string

	QuestionText    string
	QuestionDetail  string
	SuggestedAnswer string
	AnswerOptions   []string
	IsUrgent        bool
}

// CodingQuestionResult is a question after something was done with it, and
// what to answer next.
type CodingQuestionResult struct {
	Question *TeamQuestion `json:"question"`
	// IsShown says the person sees it now; otherwise it waits its turn.
	IsShown bool `json:"isShown"`
	// NextQuestion is the first one shown in the same project now, or the
	// first of any project when that one has none.
	NextQuestion *TeamQuestion `json:"nextQuestion"`
	WaitingCount int           `json:"waitingCount"`
	// DeliveryText says what became of an answer: typed into which session, or
	// why not yet.
	DeliveryText string `json:"deliveryText"`
}

// AskCodingQuestion puts a question in a project's list, when the project lets
// the one asking do so.
func (self *Team) AskCodingQuestion(ctx context.Context, agentId string, ask *CodingQuestionAsk) (*CodingQuestionResult, error) {
	if strings.TrimSpace(ask.QuestionText) == "" {
		return nil, teamRefusal("say the question")
	}
	view, err := self.viewTeamForCaller(ctx, agentId, ask.ComputerName)
	if err != nil {
		return nil, err
	}
	question := &models.CodingQuestion{AgentID: agentId, QuestionText: strings.TrimSpace(ask.QuestionText), QuestionDetail: strings.TrimSpace(ask.QuestionDetail),
		SuggestedAnswer: strings.TrimSpace(ask.SuggestedAnswer), AnswerOptions: cleanMatches(ask.AnswerOptions), IsUrgent: ask.IsUrgent, AskerName: strings.TrimSpace(ask.AskerName)}
	var asker *TeamSession
	if ask.PaneID != "" || ask.CodingSessionID != "" {
		if asker, err = view.caller(ask.ComputerName, ask.PaneID, ask.CodingSessionID); err != nil {
			return nil, err
		}
		question.AskerName, question.AskerComputerName, question.AskerPaneID, question.AskerCodingSessionID = asker.SessionName, asker.ComputerName, asker.PaneID, asker.CodingSessionID
	}
	var project *models.CodingProject
	switch {
	case strings.TrimSpace(ask.ProjectSaid) != "":
		if project, err = findCodingProject(view.projects, ask.ProjectSaid); err != nil {
			return nil, err
		}
	case asker != nil && view.projectOf[asker] != nil:
		project = view.projectOf[asker]
	default:
		names := make([]string, 0, len(view.projects))
		for _, each := range view.projects {
			names = append(names, each.ProjectName)
		}
		return nil, teamRefusal("say which project the question is about: %s", strings.Join(names, ", "))
	}
	if refusal := askRefusal(project, view, asker); refusal != nil {
		return nil, refusal
	}
	question.ProjectID = project.ID
	question.QuestionText = LinkNumbers(question.QuestionText, repositoryOfAsker(asker))
	question.QuestionDetail = LinkNumbers(question.QuestionDetail, repositoryOfAsker(asker))
	var kept *models.CodingQuestion
	result := &CodingQuestionResult{}
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		waiting, err := tx.ListCodingQuestions(agentId, project.ID, models.CodingQuestionWaiting, 0)
		if err != nil {
			return err
		}
		for _, each := range waiting {
			if each.QuestionText == question.QuestionText {
				return teamRefusal("%s-%d asks this already and still waits for an answer", project.ProjectKey, each.QuestionNumber)
			}
		}
		if kept, err = tx.CreateCodingQuestion(question); err != nil {
			return err
		}
		shown, laterCount := shownCodingQuestions(project, append(waiting, kept), time.Now())
		result.WaitingCount = len(shown) + laterCount
		for _, each := range shown {
			result.IsShown = result.IsShown || each.ID == kept.ID
		}
		if result.IsShown {
			_, err = tx.UpdateCodingQuestion(agentId, kept.ID, func(question *models.CodingQuestion) error {
				now := time.Now()
				question.NotifiedAt = &now
				return nil
			})
		}
		return err
	}); err != nil {
		return nil, teamStorageError(err)
	}
	result.Question = teamQuestionOf(project, kept)
	if result.IsShown {
		self.notices.NotifyQuestion(agentId, codingQuestionContent(result.Question))
	}
	return result, nil
}

func repositoryOfAsker(asker *TeamSession) string {
	if asker == nil {
		return ""
	}
	return asker.RepositoryURL
}

// askRefusal is why a session may not ask the person, with what to do instead,
// or nil when it may. A lead of any project may ask in another: it carries
// what its own sessions brought it.
func askRefusal(project *models.CodingProject, view *teamView, asker *TeamSession) error {
	switch project.QuestionAsker {
	case models.CodingQuestionAskerNobody:
		return teamRefusal("the sessions of %s decide for themselves: take the most sensible choice, go on, and say in your report what you chose and why", project.ProjectName)
	case models.CodingQuestionAskerLead:
		if asker == nil || asker.IsLead {
			return nil
		}
		lead := leadOf(project, view.sessions)
		if lead == nil {
			return nil
		}
		return teamRefusal("only the lead of %s asks the person. Ask the lead, %s on %s, with: teanode computer herdr send --computer %s %s \"<your question>\"; it answers you or asks the person",
			project.ProjectName, lead.SessionName, lead.ComputerName, lead.ComputerName, lead.PaneID)
	}
	return nil
}

var phraseCodingQuestionTitle = push.Phrase{English: "%s: question %s", Chinese: "%s：问题 %s", Japanese: "%s：質問 %s"}

func codingQuestionContent(question *TeamQuestion) *push.Content {
	return &push.Content{
		NotificationKind: codingQuestionNotification,
		Title:            phraseCodingQuestionTitle.In(push.LanguageEnglish, question.ProjectName, question.QuestionLabel),
		Body:             question.Question.QuestionText,
		ThreadID:         codingQuestionNotification + ":" + question.Question.ProjectID,
		CodingProjectID:  question.Question.ProjectID,
		CodingQuestionID: question.Question.ID,
		Wording: func(content *push.Content, language string) {
			content.Title = phraseCodingQuestionTitle.In(language, question.ProjectName, question.QuestionLabel)
		},
	}
}

// findCodingQuestion is a question by its id or its label, such as KIT-7, with
// its project.
func findCodingQuestion(tx db.Transaction, agentId, said string) (*models.CodingProject, *models.CodingQuestion, error) {
	said = strings.TrimSpace(said)
	projects, err := tx.ListCodingProjects(agentId)
	if err != nil {
		return nil, nil, err
	}
	if separator := strings.LastIndex(said, "-"); separator > 0 {
		if number, err := strconv.Atoi(said[separator+1:]); err == nil {
			for _, project := range projects {
				if !strings.EqualFold(project.ProjectKey, said[:separator]) {
					continue
				}
				for _, status := range []models.CodingQuestionStatus{models.CodingQuestionWaiting, models.CodingQuestionAnswered, models.CodingQuestionWithdrawn} {
					questions, err := tx.ListCodingQuestions(agentId, project.ID, status, 0)
					if err != nil {
						return nil, nil, err
					}
					for _, question := range questions {
						if question.QuestionNumber == number {
							return project, question, nil
						}
					}
				}
			}
		}
	}
	question, err := tx.GetCodingQuestion(agentId, said)
	if err != nil {
		return nil, nil, err
	}
	if question != nil {
		for _, project := range projects {
			if project.ID == question.ProjectID {
				return project, question, nil
			}
		}
	}
	return nil, nil, teamRefusal("there is no question %q; questions lists those that wait", said)
}

// closedRefusal is why a question cannot be answered, put off or taken back
// any more, or nil.
func closedRefusal(project *models.CodingProject, question *models.CodingQuestion) error {
	label := fmt.Sprintf("%s-%d", project.ProjectKey, question.QuestionNumber)
	switch question.QuestionStatus {
	case models.CodingQuestionAnswered:
		answeredAt := ""
		if question.AnsweredAt != nil {
			answeredAt = " at " + question.AnsweredAt.Format("15:04 on Jan 2")
		}
		return teamRefusal("%s was answered already%s, from %s: %q. The first answer counts; to change course, tell the session itself", label, answeredAt, question.AnsweredFrom, question.AnswerText)
	case models.CodingQuestionWithdrawn:
		return teamRefusal("%s was taken back; nobody waits for its answer", label)
	}
	return nil
}

// changeWaitingQuestion changes a question that still waits, and says what is
// next.
func (self *Team) changeWaitingQuestion(ctx context.Context, agentId, questionSaid string, modify func(*models.CodingQuestion)) (*CodingQuestionResult, error) {
	result := &CodingQuestionResult{}
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		project, question, err := findCodingQuestion(tx, agentId, questionSaid)
		if err != nil {
			return err
		}
		if question, err = tx.UpdateCodingQuestion(agentId, question.ID, func(question *models.CodingQuestion) error {
			if err := closedRefusal(project, question); err != nil {
				return err
			}
			modify(question)
			return nil
		}); err != nil {
			return err
		}
		result.Question = teamQuestionOf(project, question)
		projects, err := tx.ListCodingProjects(agentId)
		if err != nil {
			return err
		}
		waiting, err := tx.ListCodingQuestions(agentId, "", models.CodingQuestionWaiting, 0)
		if err != nil {
			return err
		}
		result.WaitingCount = len(waiting)
		for _, each := range append([]*models.CodingProject{project}, projects...) {
			shown, _ := shownCodingQuestions(each, waiting, time.Now())
			for _, next := range shown {
				if next.ID == question.ID {
					result.IsShown = true
				} else if result.NextQuestion == nil {
					result.NextQuestion = teamQuestionOf(each, next)
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return result, nil
}

// AnswerCodingQuestion records the person's answer and types it into the
// session that asked. The first answer counts.
func (self *Team) AnswerCodingQuestion(ctx context.Context, agentId, questionSaid, answerText, answeredFrom string) (*CodingQuestionResult, error) {
	answerText = strings.TrimSpace(answerText)
	if answerText == "" {
		return nil, teamRefusal("say the answer")
	}
	result, err := self.changeWaitingQuestion(ctx, agentId, questionSaid, func(question *models.CodingQuestion) {
		now := time.Now()
		question.QuestionStatus, question.AnswerText, question.AnsweredAt, question.AnsweredFrom = models.CodingQuestionAnswered, answerText, &now, answeredFrom
	})
	if err != nil {
		return nil, err
	}
	delivered, deliveryText := self.deliverCodingAnswer(ctx, result.Question)
	if delivered != nil {
		result.Question.Question = delivered
	}
	result.DeliveryText = deliveryText
	return result, nil
}

// codingQuestionPutOff is how long a question the person puts off is not shown.
const codingQuestionPutOff = 4 * time.Hour

// PostponeCodingQuestion puts a question away for a while, and then behind the
// rest of its project.
func (self *Team) PostponeCodingQuestion(ctx context.Context, agentId, questionSaid string) (*CodingQuestionResult, error) {
	result, err := self.changeWaitingQuestion(ctx, agentId, questionSaid, func(question *models.CodingQuestion) {
		now := time.Now()
		question.PostponedAt, question.IsUrgent = &now, false
	})
	if err != nil {
		return nil, err
	}
	result.DeliveryText = fmt.Sprintf("%s comes back in %d hours", result.Question.QuestionLabel, int(codingQuestionPutOff.Hours()))
	return result, nil
}

// WithdrawCodingQuestion takes a question back: nobody needs its answer.
func (self *Team) WithdrawCodingQuestion(ctx context.Context, agentId, questionSaid string) (*CodingQuestionResult, error) {
	return self.changeWaitingQuestion(ctx, agentId, questionSaid, func(question *models.CodingQuestion) {
		question.QuestionStatus = models.CodingQuestionWithdrawn
	})
}

// CodingQuestions are the questions of one project, or of all with projectSaid
// empty, in a status.
func (self *Team) CodingQuestions(ctx context.Context, agentId, projectSaid string, status models.CodingQuestionStatus, most int) ([]*TeamQuestion, error) {
	found := []*TeamQuestion{}
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		projects, err := tx.ListCodingProjects(agentId)
		if err != nil {
			return err
		}
		projectId := ""
		if strings.TrimSpace(projectSaid) != "" {
			project, err := findCodingProject(projects, projectSaid)
			if err != nil {
				return err
			}
			projectId = project.ID
		}
		questions, err := tx.ListCodingQuestions(agentId, projectId, status, most)
		if err != nil {
			return err
		}
		projectById := map[string]*models.CodingProject{}
		for _, project := range projects {
			projectById[project.ID] = project
		}
		for _, question := range questions {
			if project := projectById[question.ProjectID]; project != nil {
				found = append(found, teamQuestionOf(project, question))
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return found, nil
}

// CodingPrompts are the permission prompts answered by themselves for a
// project, the newest first, and how many there are.
func (self *Team) CodingPrompts(ctx context.Context, agentId, projectSaid string, limit, offset int) ([]*models.CodingPrompt, int, error) {
	var prompts []*models.CodingPrompt
	count := 0
	err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		projects, err := tx.ListCodingProjects(agentId)
		if err != nil {
			return err
		}
		project, err := findCodingProject(projects, projectSaid)
		if err != nil {
			return err
		}
		prompts, count, err = tx.ListCodingPrompts(agentId, project.ID, limit, offset)
		return err
	})
	return prompts, count, err
}

// deliverCodingAnswer types an answer into the session that asked, wherever
// its conversation is now, or into the project's lead when it is gone. What
// cannot be typed yet is tried again by the tick. It answers with the question
// as stored then, and what became of the answer in words.
func (self *Team) deliverCodingAnswer(ctx context.Context, asked *TeamQuestion) (*models.CodingQuestion, string) {
	question := asked.Question
	agentId := question.AgentID
	settle := func(modify func(*models.CodingQuestion)) *models.CodingQuestion {
		var settled *models.CodingQuestion
		if err := self.database.TransactionContext(context.WithoutCancel(ctx), func(tx db.Transaction) (err error) {
			settled, err = tx.UpdateCodingQuestion(agentId, question.ID, func(question *models.CodingQuestion) error { modify(question); return nil })
			return err
		}); err != nil {
			log.Warningf("cannot note what became of the answer to %s: %s", asked.QuestionLabel, err)
			return nil
		}
		return settled
	}
	view, err := self.viewTeam(ctx, agentId)
	if err != nil {
		return nil, "the answer is kept, and typed in as soon as the session can be reached"
	}
	var target *TeamSession
	for _, session := range view.sessions {
		if question.AskerCodingSessionID != "" && session.CodingSessionID == question.AskerCodingSessionID && strings.EqualFold(session.ComputerName, question.AskerComputerName) {
			target = session
		}
	}
	if target == nil && question.AskerCodingSessionID == "" && question.AskerPaneID != "" {
		target = view.session(question.AskerComputerName, question.AskerPaneID)
	}
	// Somewhere else than the one that asked: the lead has to know who did.
	forWhom := ""
	if target == nil {
		// A computer that is away may come back with the session on it.
		if question.AskerComputerName != "" && !view.isAnswering(question.AskerComputerName) {
			text := question.AskerComputerName + " does not answer now; the answer is typed in when it is back"
			return settle(func(question *models.CodingQuestion) { question.DeliveryError = text }), text
		}
		for _, project := range view.projects {
			if project.ID == question.ProjectID {
				target = leadOf(project, view.sessions)
			}
		}
		if question.AskerName != "" {
			forWhom = " asked by " + question.AskerName
		}
	}
	if target == nil {
		text := "nobody to tell: the session that asked is gone and the project has no lead running; the answer is typed in once there is one"
		return settle(func(question *models.CodingQuestion) { question.DeliveryError = text }), text
	}
	if target.IsLead && view.restarts[question.ProjectID] {
		return nil, "the answer is kept until the lead starts its new conversation"
	}
	message := fmt.Sprintf("The person's answer to %s%s (%s): %s", asked.QuestionLabel, forWhom, cutMarked(models.PlainText(question.QuestionText), 200), question.AnswerText)
	if isUncertain, err := self.typeIntoSession(ctx, agentId, target.ComputerName, target.PaneID, message); isUncertain {
		text := fmt.Sprintf("%s on %s may not have been told; look at it: %s", target.SessionName, target.ComputerName, errorprefix.ForPerson(err))
		return settle(func(question *models.CodingQuestion) {
			now := time.Now()
			question.DeliveredAt, question.DeliveryError = &now, text
		}), text
	} else if err != nil {
		text := "not typed in yet: " + errorprefix.ForPerson(err)
		return settle(func(question *models.CodingQuestion) { question.DeliveryError = text }), text
	}
	self.forgetTeamReports(agentId)
	return settle(func(question *models.CodingQuestion) {
		now := time.Now()
		question.DeliveredAt, question.DeliveryError = &now, ""
	}), fmt.Sprintf("told %s on %s", target.SessionName, target.ComputerName)
}

// deliverCodingAnswers tries the answers that could not be typed before.
func (self *Team) deliverCodingAnswers(ctx context.Context, now time.Time) {
	var undelivered []*TeamQuestion
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		questions, err := tx.ListUndeliveredCodingQuestions(now.Add(-codingAnswerKept))
		if err != nil {
			return err
		}
		for _, question := range questions {
			// The request that answered it is typing it in just now.
			if question.AnsweredAt != nil && now.Sub(*question.AnsweredAt) < time.Minute {
				continue
			}
			project, err := tx.GetCodingProject(question.AgentID, question.ProjectID)
			if err != nil {
				return err
			}
			if project != nil {
				undelivered = append(undelivered, teamQuestionOf(project, question))
			}
		}
		return nil
	}); err != nil {
		log.Warningf("cannot read the answers to deliver: %s", err)
		return
	}
	for _, question := range undelivered {
		if len(self.sessions.Computers(question.Question.AgentID)) > 0 {
			self.deliverCodingAnswer(ctx, question)
		}
	}
}

// ShownCodingQuestionCount is how many questions the person sees now, in all
// projects.
func (self *Team) ShownCodingQuestionCount(ctx context.Context, agentId string) (int, error) {
	count := 0
	err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		projects, err := tx.ListCodingProjects(agentId)
		if err != nil || len(projects) == 0 {
			return err
		}
		waiting, err := tx.ListCodingQuestions(agentId, "", models.CodingQuestionWaiting, 0)
		if err != nil {
			return err
		}
		for _, project := range projects {
			shown, _ := shownCodingQuestions(project, waiting, time.Now())
			count += len(shown)
		}
		return nil
	})
	return count, err
}
