package agent

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// Permission prompts of a project that always says yes. Only a prompt to run a
// command is answered, only with its one-time yes, and only when the whole
// command can be read; everything else is left to the person. Every answer is
// written down.

var (
	deletingCommand = regexp.MustCompile(`(?:^|[\s;&|(` + "`" + `"'/\\])(?:rm|rmdir|unlink|shred|truncate|dd|mkfs\S*|wipefs)(?:\s|$)|\s-delete\b|\bgit\s+(?:\S+\s+)*clean\b|\brmtree\b`)
	rootCommand     = regexp.MustCompile(`(?:^|[\s;&|(` + "`" + `"'/\\])(?:sudo|doas|su|pkexec|run0)(?:\s|$)`)
	forcePush       = regexp.MustCompile(`(?s)\bgit\b.*\bpush\b.*(?:\s--force|\s-[a-zA-Z]*f|\s--mirror|\s--delete|\s-d\b|\s["']?\+\S|\s["']?:\S)`)
	bareChange      = regexp.MustCompile(`(?:^|[\s;&|(])(?:cd|pushd|popd|chdir)[ \t]*(?:$|[;&|)\n-])`)
	pathInCommand   = regexp.MustCompile("[^\\s;&|()<>\"'`=,]+")
)

// oneTimeYes is the option of a prompt to run a command that says yes to this
// command alone, and the words of the prompt; false when the question is
// something else, or its beginning is off the screen.
func oneTimeYes(question *computer.HerdrQuestion) (*computer.HerdrQuestionOption, bool) {
	if question == nil || question.HerdrQuestionKind != computer.HerdrQuestionKindToolApproval || question.IsMultipleChoice || question.IsFromTranscript {
		return nil, false
	}
	text := strings.TrimSpace(question.QuestionText)
	isClaudeCommand := strings.HasPrefix(text, "Bash command")
	isCodexCommand := strings.HasPrefix(text, "Would you like to run the following") && strings.Contains(text, "$ ")
	if !isClaudeCommand && !isCodexCommand {
		return nil, false
	}
	for index := range question.Options {
		option := &question.Options[index]
		label := strings.TrimSpace(option.OptionLabel)
		if option.HerdrOptionKind == computer.HerdrOptionKindChoice && (label == "Yes" || strings.HasPrefix(label, "Yes, proceed")) {
			return option, true
		}
	}
	return nil, false
}

// isPromptForPerson says a command is one the project still asks the person
// about.
func isPromptForPerson(project *models.CodingProject, text, workingDirectory string) bool {
	if project.IsAskingBeforeSudoOrForcePush && (rootCommand.MatchString(text) || forcePush.MatchString(text)) {
		return true
	}
	return project.IsAskingBeforeDelete && deletingCommand.MatchString(text) && isReachingOutside(text, workingDirectory)
}

// isReachingOutside says a command names a place that is not surely under the
// directory: a path elsewhere, one above, or one only the shell knows. What is
// under /tmp is nobody's work.
func isReachingOutside(text, workingDirectory string) bool {
	if strings.ContainsAny(text, "$`") && !strings.Contains(text, "\n$ ") || strings.Count(text, "$") > strings.Count(text, "\n$ ") || strings.Contains(text, "xargs") {
		return true
	}
	// Without a directory it goes home, or to where it was before.
	if bareChange.MatchString(text) {
		return true
	}
	directory := homeAsTilde(workingDirectory)
	for _, word := range pathInCommand.FindAllString(text, -1) {
		isPlace := strings.HasPrefix(word, "/") || strings.HasPrefix(word, "~") || word == ".." || strings.Contains(word, "../") || strings.HasSuffix(word, "/..")
		if !isPlace {
			continue
		}
		isTemporary := strings.HasPrefix(word, "/tmp/") && len(word) > len("/tmp/")
		if strings.Contains(word, "..") || (!isTemporary && !isPathUnder(homeAsTilde(word), directory)) {
			return true
		}
	}
	return false
}

// answerCommandPrompt says yes to a session's permission prompt when its
// project always does, and says whether it did.
func (self *Agent) answerCommandPrompt(agentId string, attached *attachedComputer, session *computer.HerdrSession) bool {
	question := session.Question
	option, isCommand := oneTimeYes(question)
	if !isCommand {
		return false
	}
	ctx, cancel := context.WithTimeout(self.ctx, time.Minute)
	defer cancel()
	var projects []*models.CodingProject
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		projects, err = tx.ListCodingProjects(agentId)
		return err
	}); err != nil {
		return false
	}
	isAnyAlwaysYes := false
	for _, project := range projects {
		isAnyAlwaysYes = isAnyAlwaysYes || project.CommandPromptPolicy == models.CodingCommandPromptAlwaysYes
	}
	if !isAnyAlwaysYes {
		return false
	}
	view, err := self.viewTeam(ctx, agentId)
	if err != nil {
		return false
	}
	seen := view.session(attached.name, session.PaneID)
	if seen == nil {
		return false
	}
	project := view.projectOf[seen]
	if project == nil || project.CommandPromptPolicy != models.CodingCommandPromptAlwaysYes || isPromptForPerson(project, question.QuestionText, session.WorkingDirectory) {
		return false
	}
	answered, err := self.AnswerHerdrQuestion(ctx, agentId, attached.name, session.PaneID, question.QuestionFingerprint, []int{option.OptionNumber}, []string{option.OptionLabel}, "")
	if err != nil {
		log.Warningf("cannot say yes to the command %q on %q asks about: %s", seen.SessionName, attached.name, err)
		return false
	}
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		_, err := tx.CreateCodingPrompt(&models.CodingPrompt{AgentID: agentId, ProjectID: project.ID, ComputerName: attached.name, PaneID: session.PaneID, PaneName: seen.SessionName,
			PromptText: question.QuestionText, AnsweredWith: answered.AnsweredWith})
		return err
	}); err != nil {
		log.Warningf("cannot write down a prompt answered for %q: %s", seen.SessionName, err)
	}
	return answered.IsAnswerAccepted
}

// answerWaitingPrompts looks at the prompts that wait already in a project
// that has just begun to say yes.
func (self *Agent) answerWaitingPrompts(agentId, projectId string) {
	self.waitGroup.Add(1)
	go func() {
		defer deferutil.Recover()
		defer self.waitGroup.Done()
		view, err := self.viewTeam(self.ctx, agentId)
		if err != nil {
			return
		}
		for _, session := range view.sessions {
			project := view.projectOf[session]
			if project == nil || project.ID != projectId || session.Question == nil {
				continue
			}
			attached, err := self.herdrComputer(agentId, session.ComputerName)
			if err != nil {
				continue
			}
			if self.answerCommandPrompt(agentId, attached, &computer.HerdrSession{PaneID: session.PaneID, WorkingDirectory: session.WorkingDirectory, Question: session.Question}) {
				if err := self.SettleFeedItemsOfSession(self.ctx, agentId, session.ComputerName, session.PaneID, "Yes"); err != nil {
					log.Warningf("cannot settle the card of a prompt answered for %q: %s", session.SessionName, err)
				}
			}
		}
	}()
}
