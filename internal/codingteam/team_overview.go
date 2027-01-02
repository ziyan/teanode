package codingteam

import (
	"context"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// A project at a glance: what its lead reports of the whole of it, what changed
// since the person last looked, and what TeaNode counts by itself.
// docs/subsystems/coding-team.md.

const (
	// The lengths of what a lead reports: all of it is read at a glance, on a
	// phone.
	headlineCharacters  = 160
	stepLabelCharacters = 30
	nextTextCharacters  = 80

	// projectSampleEvery is how often it is noted how a project stands.
	projectSampleEvery = 10 * time.Minute

	// changeSinceMost is how far back what is new is told from.
	changeSinceMost = 24 * time.Hour

	// projectWorkRefreshedAfter is how old the counts of a project's changes
	// get before they are read again behind the page.
	projectWorkRefreshedAfter = 5 * time.Minute

	// computerSampleEvery and computerSamplesMost are the graph of a computer:
	// the last hour.
	computerSampleEvery = 2 * time.Minute
	computerSamplesMost = 30

	// activityStep is how much time a point of a project's graph stands for.
	activityStep = 30 * time.Minute
)

// TeamChangeCounts are how the pull and merge requests of a project stand.
type TeamChangeCounts struct {
	// MergedTodayCount is since midnight, on the person's clock.
	MergedTodayCount int `json:"mergedTodayCount"`
	OpenCount        int `json:"openCount"`
	// FailingCount is how many of the open ones have a failed check.
	FailingCount int `json:"failingCount"`
}

// ComputerSample is how busy a computer was for a while.
type ComputerSample struct {
	SampledAt      time.Time `json:"sampledAt"`
	CPUUsedPercent float64   `json:"cpuUsedPercent"`
	readingCount   int
}

// ProjectActivity is how many of a project's sessions were at work over a past
// day, and when its changes were merged.
type ProjectActivity struct {
	ActivityStartsAt    time.Time `json:"activityStartsAt"`
	ActivityStepMinutes int       `json:"activityStepMinutes"`
	// WorkingSessionCounts are the average of each step, nil where nobody
	// looked.
	WorkingSessionCounts []*float64           `json:"workingSessionCounts"`
	MergedAts            []time.Time          `json:"mergedAts"`
	MergedItems          []*ProjectMergedItem `json:"mergedItems,omitempty"`
}

// ProjectMergedItem identifies one change on the graph, even before the last visit.
type ProjectMergedItem struct {
	ItemLabel string    `json:"itemLabel"`
	ItemTitle string    `json:"itemTitle"`
	ItemURL   string    `json:"itemUrl"`
	MergedAt  time.Time `json:"mergedAt"`
}

// CodingProjectReport is what a lead says of its project; what is nil stays as
// it was.
type CodingProjectReport struct {
	CodingSessionID string
	// ProjectSaid names the project; empty is the one that the session in
	// PaneID leads.
	ProjectSaid  string
	ComputerName string
	PaneID       string

	ProgressFraction *float64
	HeadlineText     *string
	ProjectSteps     *[]models.CodingProjectStep
	NextText         *string
	// PictureAttachmentID is a picture whose bytes are to come; an empty one
	// takes the picture away.
	PictureAttachmentID *string
}

// reportLine is a reported text on one line, refused when it is too long.
func reportLine(what, text string, most int) (string, error) {
	text = strings.Join(strings.Fields(typableText(text)), " ")
	if count := utf8.RuneCountInString(text); count > most {
		return "", teamRefusal("the %s is %d characters and may have %d: it is read at a glance", what, count, most)
	}
	return text, nil
}

func (self *CodingProjectReport) check() (err error) {
	if self.ProgressFraction == nil && self.HeadlineText == nil && self.ProjectSteps == nil && self.NextText == nil && self.PictureAttachmentID == nil {
		return teamRefusal("say what to report: how far the project is, a sentence, its steps, what is next or a picture")
	}
	if fraction := self.ProgressFraction; fraction != nil && (math.IsNaN(*fraction) || *fraction < 0 || *fraction > 1) {
		return teamRefusal("how far the project is, is a number from 0 to 1")
	}
	if self.HeadlineText != nil {
		if *self.HeadlineText, err = reportLine("sentence", *self.HeadlineText, headlineCharacters); err != nil {
			return err
		}
	}
	if self.NextText != nil {
		if *self.NextText, err = reportLine("text of what is next", *self.NextText, nextTextCharacters); err != nil {
			return err
		}
	}
	if self.ProjectSteps == nil {
		return nil
	}
	if len(*self.ProjectSteps) > models.CodingProjectStepsMost {
		return teamRefusal("%d steps are more than the %d that fit in a row; join some", len(*self.ProjectSteps), models.CodingProjectStepsMost)
	}
	for index := range *self.ProjectSteps {
		step := &(*self.ProjectSteps)[index]
		if step.StepLabel, err = reportLine("name of a step", step.StepLabel, stepLabelCharacters); err != nil {
			return err
		}
		if step.StepLabel == "" {
			return teamRefusal("each step needs a name")
		}
		if !step.StepState.IsValid() {
			return teamRefusal("the step %q is done, in_progress, waiting_for_person or not_started, not %q", step.StepLabel, step.StepState)
		}
	}
	return nil
}

// ReportCodingProject keeps what a lead says of its project.
func (self *Team) ReportCodingProject(ctx context.Context, agentId string, report *CodingProjectReport) (*models.CodingProject, error) {
	if err := report.check(); err != nil {
		return nil, err
	}
	projectSaid := report.ProjectSaid
	if projectSaid == "" || report.CodingSessionID != "" || report.PaneID != "" {
		if report.PaneID == "" && report.CodingSessionID == "" {
			return nil, teamRefusal("say the project")
		}
		view, err := self.viewTeamForCaller(ctx, agentId, report.ComputerName)
		if err != nil {
			return nil, err
		}
		session, err := view.caller(report.ComputerName, report.PaneID, report.CodingSessionID)
		if err != nil {
			return nil, err
		}
		if !session.IsLead {
			return nil, teamRefusal("%s leads no project; how far its own work is goes with progress", session.SessionName)
		}
		if projectSaid != "" {
			named, err := findCodingProject(view.projects, projectSaid)
			if err != nil {
				return nil, err
			}
			if named.ID != view.projectOf[session].ID {
				return nil, teamRefusal("this session does not lead that project")
			}
		}
		projectSaid = view.projectOf[session].ID
	}
	var reported *models.CodingProject
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		projects, err := tx.ListCodingProjects(agentId)
		if err != nil {
			return err
		}
		project, err := findCodingProject(projects, projectSaid)
		if err != nil {
			return err
		}
		reported, err = tx.UpdateCodingProject(agentId, project.ID, func(project *models.CodingProject) error {
			now := time.Now()
			project.ReportedAt = &now
			if report.ProgressFraction != nil {
				project.ProgressFraction = report.ProgressFraction
			}
			if report.HeadlineText != nil {
				project.HeadlineText = *report.HeadlineText
			}
			if report.ProjectSteps != nil {
				project.ProjectSteps = *report.ProjectSteps
			}
			if report.NextText != nil {
				project.NextText = *report.NextText
			}
			if report.PictureAttachmentID != nil {
				project.UploadingPictureAttachmentID = *report.PictureAttachmentID
				if *report.PictureAttachmentID == "" {
					project.PictureAttachmentID = ""
				}
			}
			return nil
		})
		return err
	}); err != nil {
		return nil, teamStorageError(err)
	}
	return reported, nil
}

// FinishCodingProjectPicture shows a picture whose bytes have arrived on the
// project that waits for it. A picture nothing waits for any more is left to be
// cleaned up.
func FinishCodingProjectPicture(tx db.Transaction, agentId, attachmentId string) error {
	projects, err := tx.ListCodingProjects(agentId)
	if err != nil {
		return err
	}
	for _, project := range projects {
		if project.UploadingPictureAttachmentID != attachmentId {
			continue
		}
		_, err := tx.UpdateCodingProject(agentId, project.ID, func(project *models.CodingProject) error {
			if project.UploadingPictureAttachmentID == attachmentId {
				project.PictureAttachmentID, project.UploadingPictureAttachmentID = attachmentId, ""
			}
			return nil
		})
		return err
	}
	return nil
}

// sampleProjects notes how each project of the view stands, every few minutes.
func (self *Team) sampleProjects(ctx context.Context, agentId string, view *teamView, now time.Time) {
	if now.Sub(self.lastProjectSamples[agentId]) < projectSampleEvery {
		return
	}
	if self.lastProjectSamples == nil {
		self.lastProjectSamples = map[string]time.Time{}
	}
	self.lastProjectSamples[agentId] = now
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		if err := tx.SaveUsageSamples(usageSamples(agentId, view.accounts, now)); err != nil {
			return err
		}
		if !slices.ContainsFunc(view.computers, func(one *TeamComputer) bool { return one.IsAnswering && one.areSessionsKnown }) {
			return nil
		}
		for _, project := range view.projects {
			if err := view.rememberAccounts(tx, project); err != nil {
				return err
			}
			sample := &models.CodingProjectSample{ProjectID: project.ID, SampledAt: now, ProgressFraction: view.progressOf(project)}
			for _, session := range view.sessionsOf(project) {
				sample.SessionCount++
				if session.HerdrSessionState == computer.HerdrSessionStateWorking {
					sample.WorkingSessionCount++
				}
			}
			if err := tx.CreateCodingProjectSample(sample); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		log.Warningf("cannot note how the coding projects of agent %q stand: %s", agentId, err)
	}
}

// progressOf is how far a project is: what was reported of it, or else what its
// lead says of its own work.
func (self *teamView) progressOf(project *models.CodingProject) *float64 {
	if project.ProgressFraction != nil {
		return project.ProgressFraction
	}
	for _, session := range self.sessions {
		if session.IsLead && self.projectOf[session] == project {
			return session.ProgressFraction
		}
	}
	return nil
}

// changeSince is the moment what is new in a project is told from: when the
// person last looked, a day ago at most.
func changeSince(project *models.CodingProject, now time.Time) time.Time {
	since := now.Add(-changeSinceMost)
	if project.LastLookedAt != nil && project.LastLookedAt.After(since) {
		return *project.LastLookedAt
	}
	return since
}

// fillProgressChange says how much further a project is than at a moment, as
// far as that was noted.
func fillProgressChange(tx db.Transaction, one *TeamProject, since time.Time) error {
	one.ProgressChange, one.ChangeSinceAt = nil, nil
	if one.ProgressFraction == nil {
		return nil
	}
	sample, err := tx.GetCodingProjectSampleAt(one.Project.ID, since)
	if err != nil || sample == nil || sample.ProgressFraction == nil {
		return err
	}
	if sample.SampledAt.After(since) {
		since = sample.SampledAt
	}
	change := *one.ProgressFraction - *sample.ProgressFraction
	one.ProgressChange, one.ChangeSinceAt = &change, &since
	return nil
}

// pausedUntil says whether a project stands still because a plan is used up,
// and until when, nil when that is not known.
func (self *teamView) pausedUntil(project *models.CodingProject) (bool, *time.Time) {
	isPaused, until := false, (*time.Time)(nil)
	for _, session := range self.sessionsOf(project) {
		if session.HerdrSessionState == computer.HerdrSessionStateWorking {
			return false, nil
		}
		if !session.IsLead && session.CodingGoalState != computer.CodingGoalStateActive {
			continue
		}
		for _, account := range self.accounts {
			if account.AccountKey != session.AccountKey || !account.IsUsedUp {
				continue
			}
			isPaused = true
			if account.UsedUpUntil != nil && (until == nil || account.UsedUpUntil.Before(*until)) {
				until = account.UsedUpUntil
			}
		}
	}
	return isPaused, until
}

// changeCountsOf counts a project's changes from the work read last, nil while
// none was.
func (self *Team) changeCountsOf(agentId string, project *models.CodingProject, sessions []*TeamSession, midnight time.Time) *TeamChangeCounts {
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	var counts *TeamChangeCounts
	for _, repositoryUrl := range repositoriesOf(project, sessions) {
		kept := self.teamWork[agentId+"\x00"+repositoryUrl]
		if kept == nil || kept.work == nil {
			continue
		}
		if counts == nil {
			counts = &TeamChangeCounts{}
		}
		for _, change := range kept.work.OpenChanges {
			counts.OpenCount++
			if change.ChangeChecksState == computer.ChangeChecksFailed {
				counts.FailingCount++
			}
		}
		for _, change := range kept.work.MergedChanges {
			if change.MergedAt != nil && !change.MergedAt.Before(midnight) {
				counts.MergedTodayCount++
			}
		}
	}
	return counts
}

// ownerOf is the person an agent is of, or nil.
func ownerOf(tx db.Transaction, agentId string) (*models.User, error) {
	found, err := tx.GetAgent(agentId)
	if err != nil || found == nil {
		return nil, err
	}
	return tx.GetUser(found.UserID)
}

// knownProjectWork is what was read last of a project's pull and merge requests,
// without asking for them again.
func (self *Team) knownProjectWork(agentId string, project *models.CodingProject, sessions []*TeamSession, since time.Time) []*TeamWorkItem {
	repositoryWorks := self.knownRepositoryWorks(agentId, repositoriesOf(project, sessions))
	var items []*TeamWorkItem
	for _, work := range repositoryWorks {
		items = append(items, workItemsOf(work, sessions, since)...)
	}
	return items
}

func (self *Team) knownRepositoryWorks(agentId string, repositoryUrls []string) []*computer.RepositoryWork {
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	var repositoryWorks []*computer.RepositoryWork
	for _, repositoryUrl := range repositoryUrls {
		if kept := self.teamWork[agentId+"\x00"+repositoryUrl]; kept != nil && kept.work != nil {
			repositoryWorks = append(repositoryWorks, kept.work)
		}
	}
	return repositoryWorks
}

// midnightOf is when the day began on the person's clock.
func midnightOf(owner *models.User, now time.Time) time.Time {
	location := time.Local
	if owner != nil && owner.Timezone != "" {
		if loaded, err := time.LoadLocation(owner.Timezone); err == nil {
			location = loaded
		}
	}
	year, month, day := now.In(location).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, location)
}

// refreshProjectWork reads the pull and merge requests of every project again
// behind the page that is being looked at, when what is known of them is old:
// asking for them takes longer than a page may.
func (self *Team) refreshProjectWork(agentId string, view *teamView) {
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	if self.teamWorkRefreshedAt == nil {
		self.teamWorkRefreshedAt = map[string]time.Time{}
	}
	if view.observedAt.Sub(self.teamWorkRefreshedAt[agentId]) < projectWorkRefreshedAfter {
		return
	}
	self.teamWorkRefreshedAt[agentId] = view.observedAt
	self.waitGroup.Add(1)
	go func() {
		defer self.waitGroup.Done()
		defer deferutil.Recover()
		ctx, cancel := context.WithTimeout(self.ctx, 3*time.Minute)
		defer cancel()
		for _, project := range view.projects {
			self.projectWork(ctx, agentId, project, view.sessionsOf(project), view.observedAt.Add(-changeSinceMost), false)
		}
	}()
}

// noteComputerLoad adds what a computer just said of its processor to its
// graph. The caller holds teamMutex.
func (self *Team) noteComputerLoad(key string, health *computer.ComputerHealth, now time.Time) {
	if health == nil || health.CPUUsedPercent == nil {
		return
	}
	if self.computerSamples == nil {
		self.computerSamples = map[string][]*ComputerSample{}
	}
	samples := self.computerSamples[key]
	if count := len(samples); count > 0 && now.Sub(samples[count-1].SampledAt) < computerSampleEvery {
		// A new value in place of the old one: others may be reading that.
		last := *samples[count-1]
		last.CPUUsedPercent = (last.CPUUsedPercent*float64(last.readingCount) + *health.CPUUsedPercent) / float64(last.readingCount+1)
		last.readingCount++
		samples = append(slices.Clone(samples[:count-1]), &last)
	} else {
		samples = append(slices.Clone(samples), &ComputerSample{SampledAt: now, CPUUsedPercent: *health.CPUUsedPercent, readingCount: 1})
	}
	oldest := now.Add(-computerSampleEvery * computerSamplesMost)
	self.computerSamples[key] = slices.DeleteFunc(samples, func(sample *ComputerSample) bool { return sample.SampledAt.Before(oldest) })
}

// computerSamplesOf is a computer's graph, empty when it was never looked at.
func (self *Team) computerSamplesOf(key string) []*ComputerSample {
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	return append([]*ComputerSample{}, self.computerSamples[key]...)
}

// activityOf draws samples as the day until a moment.
func activityOf(samples []*models.CodingProjectSample, workItems []*TeamWorkItem, now time.Time) *ProjectActivity {
	since := now.Add(-changeSinceMost)
	// The first and last half hours can both be partial.
	start := since.Truncate(activityStep)
	stepCount := int(now.Sub(start)/activityStep) + 1
	activity := &ProjectActivity{
		ActivityStartsAt: start, ActivityStepMinutes: int(activityStep / time.Minute),
		WorkingSessionCounts: make([]*float64, stepCount),
		MergedAts:            []time.Time{}, MergedItems: []*ProjectMergedItem{},
	}
	totals, sampleCounts := make([]int, stepCount), make([]int, stepCount)
	for _, sample := range samples {
		if step := int(sample.SampledAt.Sub(activity.ActivityStartsAt) / activityStep); !sample.SampledAt.Before(since) && !sample.SampledAt.After(now) {
			totals[step] += sample.WorkingSessionCount
			sampleCounts[step]++
		}
	}
	for step, count := range sampleCounts {
		if count > 0 {
			average := math.Round(10*float64(totals[step])/float64(count)) / 10
			activity.WorkingSessionCounts[step] = &average
		}
	}
	for _, item := range workItems {
		if item.MergedAt != nil && item.MergedAt.After(since) && !item.MergedAt.After(now) {
			activity.MergedItems = append(activity.MergedItems, &ProjectMergedItem{
				ItemLabel: item.ItemLabel, ItemTitle: item.ItemTitle, ItemURL: item.ItemURL, MergedAt: *item.MergedAt,
			})
			activity.MergedAts = append(activity.MergedAts, *item.MergedAt)
		}
	}
	slices.SortFunc(activity.MergedAts, time.Time.Compare)
	slices.SortStableFunc(activity.MergedItems, func(left, right *ProjectMergedItem) int {
		return right.MergedAt.Compare(left.MergedAt)
	})
	return activity
}

const (
	// openingCharacters is how much of a message a row shows, and
	// openingEnoughCharacters after how many no other paragraph is added.
	openingCharacters       = 280
	openingEnoughCharacters = 100
)

// blockLinePattern is a line that begins something other than a paragraph: a
// heading, a list item, a quote, a table, a fence or a rule.
var blockLinePattern = regexp.MustCompile("^(#{1,6}\\s|[-*+]\\s|\\d+[.)]\\s|>|\\||```|~~~|(?:-{3,}|\\*{3,}|_{3,})$)")

// messageOpeningOf is how a Markdown message begins, on one line: its first words that
// are a paragraph, or the first ones in plain words when it has none.
func messageOpeningOf(markdown string) string {
	opening := ""
	for _, block := range strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n\n") {
		var words []string
		isParagraph := true
		for _, line := range strings.Split(block, "\n") {
			if line = strings.TrimSpace(line); blockLinePattern.MatchString(line) {
				isParagraph = false
				break
			}
			words = append(words, strings.Fields(line)...)
		}
		opening = strings.TrimSpace(opening + " " + strings.Join(words, " "))
		if opening != "" && (!isParagraph || utf8.RuneCountInString(opening) >= openingEnoughCharacters) {
			break
		}
	}
	if opening == "" {
		opening = strings.Join(strings.Fields(models.PlainText(markdown)), " ")
	}
	if utf8.RuneCountInString(opening) > openingCharacters {
		// In plain words, so that the cut lands in no link.
		opening = cutMarked(strings.Join(strings.Fields(models.PlainText(opening)), " "), openingCharacters)
	}
	return opening
}
