package agent

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// The status card of a project: what stood out since the last one, in a layout
// of its own, and in plain words for whoever cannot draw it.

// statusFinishedMost is how many finished pieces of work the card names.
const statusFinishedMost = 5

// feedProjectLayout is the content of a project's status card: the project as
// it stood when the card was posted.
type feedProjectLayout struct {
	ProjectID        string                     `json:"projectId"`
	ProjectName      string                     `json:"projectName"`
	ProgressFraction *float64                   `json:"progressFraction,omitempty"`
	ProgressChange   *float64                   `json:"progressChange,omitempty"`
	ChangeSinceAt    *time.Time                 `json:"changeSinceAt,omitempty"`
	HeadlineText     string                     `json:"headlineText,omitempty"`
	ProjectSteps     []models.CodingProjectStep `json:"projectSteps"`
	NextText         string                     `json:"nextText,omitempty"`

	WorkingSessionCount int        `json:"workingSessionCount"`
	SessionCount        int        `json:"sessionCount"`
	IsPaused            bool       `json:"isPaused,omitempty"`
	PausedUntil         *time.Time `json:"pausedUntil,omitempty"`

	// FinishedItems were merged since ChangeSinceAt, the last first, and
	// FinishedCount is how many there are in all.
	FinishedItems []feedProjectItem `json:"finishedItems"`
	FinishedCount int               `json:"finishedCount"`
	Activity      *ProjectActivity  `json:"activity,omitempty"`

	// Question is the first one that waits for the person. It is taken off the
	// card once it is answered.
	Question *feedProjectQuestion `json:"question,omitempty"`
}

type feedProjectItem struct {
	ItemLabel string `json:"itemLabel"`
	ItemTitle string `json:"itemTitle"`
	ItemURL   string `json:"itemUrl"`
}

type feedProjectQuestion struct {
	QuestionID      string   `json:"questionId"`
	QuestionLabel   string   `json:"questionLabel"`
	QuestionText    string   `json:"questionText"`
	QuestionDetail  string   `json:"questionDetail,omitempty"`
	SuggestedAnswer string   `json:"suggestedAnswer,omitempty"`
	AnswerOptions   []string `json:"answerOptions"`
	IsUrgent        bool     `json:"isUrgent,omitempty"`
}

// projectLayoutOf is the content of a project's status card. workItems are what
// is known of its pull and merge requests.
func projectLayoutOf(one *TeamProject, workItems []*TeamWorkItem, activity *ProjectActivity, since time.Time, isReportFresh bool) *feedProjectLayout {
	project := one.Project
	layout := &feedProjectLayout{
		ProjectID: project.ID, ProjectName: project.ProjectName, ProgressFraction: one.ProgressFraction, ProgressChange: one.ProgressChange, ChangeSinceAt: &since,
		ProjectSteps: append([]models.CodingProjectStep{}, project.ProjectSteps...), WorkingSessionCount: one.WorkingSessionCount, SessionCount: len(one.Sessions),
		IsPaused: one.IsPaused, PausedUntil: one.PausedUntil, FinishedItems: []feedProjectItem{}, Activity: activity,
	}
	if isReportFresh {
		layout.HeadlineText, layout.NextText = project.HeadlineText, project.NextText
	}
	var finished []*TeamWorkItem
	for _, item := range workItems {
		if item.TeamWorkState == TeamWorkMerged && item.MergedAt != nil && item.MergedAt.After(since) {
			finished = append(finished, item)
		}
	}
	slices.SortStableFunc(finished, func(left, right *TeamWorkItem) int { return right.MergedAt.Compare(*left.MergedAt) })
	layout.FinishedCount = len(finished)
	for _, item := range finished[:min(len(finished), statusFinishedMost)] {
		layout.FinishedItems = append(layout.FinishedItems, feedProjectItem{ItemLabel: item.ItemLabel, ItemTitle: item.ItemTitle, ItemURL: item.ItemURL})
	}
	if len(one.ShownQuestions) > 0 {
		shown := one.ShownQuestions[0]
		layout.Question = &feedProjectQuestion{QuestionID: shown.Question.ID, QuestionLabel: shown.QuestionLabel, QuestionText: shown.Question.QuestionText, QuestionDetail: shown.Question.QuestionDetail,
			SuggestedAnswer: shown.Question.SuggestedAnswer, AnswerOptions: append([]string{}, shown.Question.AnswerOptions...), IsUrgent: shown.Question.IsUrgent}
	}
	return layout
}

// bodyIn is the card in words: the sentence, the steps and what is next.
func (self *feedProjectLayout) bodyIn(language string) string {
	lines := []string{self.HeadlineText}
	marks := map[models.CodingStepState]string{models.CodingStepDone: "✓", models.CodingStepInProgress: "◐", models.CodingStepWaitingForPerson: "?", models.CodingStepNotStarted: "○"}
	var steps []string
	for _, step := range self.ProjectSteps {
		steps = append(steps, marks[step.StepState]+" "+step.StepLabel)
	}
	if len(steps) > 0 {
		lines = append(lines, strings.Join(steps, " · "))
	}
	for _, item := range self.FinishedItems {
		lines = append(lines, fmt.Sprintf("- [%s](%s) %s", item.ItemLabel, item.ItemURL, item.ItemTitle))
	}
	if self.NextText != "" {
		lines = append(lines, phraseStatusNext.In(language, self.NextText))
	}
	return strings.TrimSpace(strings.Join(lines, "\n\n"))
}

// CurrentProjectLayout is a status card's content without an answered, withdrawn
// or postponed question.
func CurrentProjectLayout(tx db.Transaction, item *models.AgentFeedItem) (string, error) {
	if item.FeedCardLayout != models.FeedLayoutProject {
		return item.LayoutContent, nil
	}
	var layout feedProjectLayout
	if err := json.Unmarshal([]byte(item.LayoutContent), &layout); err != nil || layout.Question == nil {
		return item.LayoutContent, nil
	}
	question, err := tx.GetCodingQuestion(item.AgentID, layout.Question.QuestionID)
	if err != nil {
		return "", err
	}
	if question == nil || question.QuestionStatus != models.CodingQuestionWaiting || isCodingQuestionPostponed(question, time.Now()) {
		layout.Question = nil
	} else if layout.Question.IsUrgent != question.IsUrgent {
		layout.Question.IsUrgent = question.IsUrgent
	} else {
		return item.LayoutContent, nil
	}
	encoded, err := json.Marshal(&layout)
	return string(encoded), err
}
