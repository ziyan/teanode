package agent

import (
	"context"
	"errors"
	"strings"

	"github.com/ziyan/teanode/internal/codingteam"
	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
)

func (self *Agent) Team() *codingteam.Team { return self.team }

type teamBridge struct{ worker *Agent }

func teamComputer(attached *attachedComputer) *codingteam.Computer {
	return &codingteam.Computer{Name: attached.name, HasFeature: attached.HasFeature, Ask: attached.askHerdrInto}
}

func (self teamBridge) ComputerAgentIDs() []string {
	self.worker.computersMutex.Lock()
	defer self.worker.computersMutex.Unlock()
	var agentIds []string
	for agentId, attached := range self.worker.computers {
		if len(attached) > 0 {
			agentIds = append(agentIds, agentId)
		}
	}
	return agentIds
}

func (self teamBridge) Computers(agentId string) []*codingteam.Computer {
	var computers []*codingteam.Computer
	for _, attached := range self.worker.herdrComputers(agentId) {
		computers = append(computers, teamComputer(attached))
	}
	return computers
}

func (self teamBridge) Computer(agentId, computerName string) (*codingteam.Computer, error) {
	attached, err := self.worker.herdrComputer(agentId, computerName)
	if err != nil {
		return nil, err
	}
	return teamComputer(attached), nil
}

func (self teamBridge) Read(ctx context.Context, agentId, computerName string, arguments *computer.HerdrArguments) (*computer.HerdrReadResult, error) {
	read, err := self.worker.ReadHerdrSession(ctx, agentId, computerName, arguments)
	if err != nil {
		return nil, err
	}
	return read.HerdrReadResult, nil
}

func (self teamBridge) Send(ctx context.Context, agentId, computerName string, arguments *computer.HerdrArguments) (bool, error) {
	if _, err := self.worker.sendHerdrSession(ctx, agentId, computerName, arguments, nil); err != nil {
		var unanswered *unansweredError
		return errors.As(err, &unanswered) || strings.Contains(err.Error(), "may not have been typed"), err // error-text-audit: raw text decides whether typing may have happened.
	}
	return false, nil
}

func (self teamBridge) Answer(ctx context.Context, agentId, computerName, paneId, fingerprint string, option *computer.HerdrQuestionOption) (*computer.HerdrAnswerResult, error) {
	answer, err := self.worker.AnswerHerdrQuestion(ctx, agentId, computerName, paneId, fingerprint, []int{option.OptionNumber}, []string{option.OptionLabel}, "")
	if err != nil {
		return nil, err
	}
	return answer.HerdrAnswerResult, nil
}

func (self teamBridge) Open(ctx context.Context, agentId, computerName, directory, kind, name string, shouldSkipPermissions bool, besidePaneId string) (*codingteam.HerdrSession, error) {
	opened, err := self.worker.OpenHerdrSession(ctx, agentId, computerName, directory, kind, name, shouldSkipPermissions, besidePaneId)
	if err != nil {
		return nil, err
	}
	return &codingteam.HerdrSession{ComputerName: opened.ComputerName, HerdrSession: opened.HerdrSession}, nil
}

func (self teamBridge) Close(ctx context.Context, agentId, computerName, paneId string) error {
	_, err := self.worker.CloseHerdrSession(ctx, agentId, computerName, paneId)
	return err
}

func (self teamBridge) Post(ctx context.Context, agentId string, item *models.AgentFeedItem) error {
	_, _, err := self.worker.PostFeedItem(ctx, &FeedPost{AgentID: agentId, Item: item})
	return err
}

func (self teamBridge) Settle(ctx context.Context, agentId, computerName, paneId, answerText string) error {
	return self.worker.SettleFeedItemsOfSession(ctx, agentId, computerName, paneId, answerText)
}

func (self teamBridge) NotifyQuestion(agentId string, content *push.Content) {
	content.Body = PhoneBody(content.Body)
	self.worker.notifyPhones(agentId, models.NotificationQuestion, content)
}

func (self teamBridge) Language(agent *models.Agent, user *models.User) string {
	return Language(agent, user)
}
