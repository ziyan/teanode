package codingteam

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// What the worker's tick does for the coding team without a model: it types
// what waits for a session to be idle, asks each lead for its status on the
// schedule the person set, tells sessions what they wait for, and opens a lead again that is gone.

const (
	// statusMarker begins a lead's answer to the question for its status.
	statusMarker = "Status:"

	// statusWait is how long a lead has to answer it.
	statusWait = 10 * time.Minute

	// leadGoneAfter is how long a lead is gone, on a computer that answers,
	// before it is opened again, and leadRetryAfter how long until the next
	// try when that failed.
	leadGoneAfter  = 2 * time.Minute
	leadRetryAfter = 10 * time.Minute

	// leadLookEvery is how often a lead is looked for.
	leadLookEvery = time.Minute

	statusCharacters = 1500
)

const statusRequest = statusOpening + " of %[1]s. Run teanode team report \"<headline>\" --project %[1]s --progress <0 to 1> --step \"done=<step>\" --step \"in_progress=<step>\" --step \"not_started=<step>\" --next \"<what and when>\". Give three to eight steps. If unavailable, answer in six lines beginning with Status:."

const (
	// reportCurrent is how old a report may be that saves asking the lead for
	// one, and pictureWait how long a card waits for its picture's bytes.
	reportCurrent = 10 * time.Minute
	pictureWait   = 30 * time.Second
)

// Tick does all of that once, in the background.
func (self *Team) Tick(ctx context.Context, now time.Time) {
	if !self.tendingTeams.CompareAndSwap(false, true) {
		return
	}
	self.waitGroup.Add(1)
	go func() {
		defer self.waitGroup.Done()
		defer self.tendingTeams.Store(false)
		defer deferutil.Recover()
		if now.Sub(self.lastHistoryPrune) >= time.Hour {
			if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error { return tx.PruneCodingHistory(now) }); err != nil {
				log.Warningf("cannot prune coding history: %s", err)
			} else {
				self.lastHistoryPrune = now
			}
		}
		self.advanceAssignments(ctx, now)
		self.deliverCodingAnswers(ctx, now)
		if now.Sub(self.lastWatchLook) >= watchLookEvery {
			self.lastWatchLook = now
			self.tellCodingWatchers(ctx, now)
		}
		var projects []db.CodingProjectToTend
		if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
			projects, err = tx.ListCodingProjectsToTend()
			return err
		}); err != nil {
			log.Warningf("cannot read the coding projects to tend: %s", err)
			return
		}
		// tendingTeams is held, so nobody else reads or writes this.
		isLeadLookDue := now.Sub(self.lastLeadLook) >= leadLookEvery
		if isLeadLookDue {
			self.lastLeadLook = now
		}
		views := map[string]*teamView{}
		for _, pending := range projects {
			project := pending.Project
			isStatusLookDue := !pending.HasWaitingStatusRequest && project.StatusUpdateMinutes > 0 && (isStatusAsked(project) || isStatusDue(project, now))
			isLeadLooked := project.IsLeadKeptRunning && isLeadLookDue
			if !isStatusLookDue && !isLeadLooked && !pending.HasWaitingMessages || len(self.sessions.Computers(project.AgentID)) == 0 {
				continue
			}
			if views[project.AgentID] == nil {
				view, err := self.viewTeam(ctx, project.AgentID)
				if err != nil {
					log.Warningf("cannot look at the coding sessions of agent %q: %s", project.AgentID, err)
					continue
				}
				views[project.AgentID] = view
			}
			view := views[project.AgentID]
			if view.restarts[project.ID] {
				continue
			}
			lead := leadOf(project, view.sessions)
			if isLeadLooked {
				self.keepLeadRunning(ctx, view, project, lead, now)
			}
			if isStatusLookDue {
				self.updateStatus(ctx, view, project, lead, now)
			}
			if pending.HasWaitingMessages || isStatusLookDue {
				self.deliverLeadMessages(ctx, project, lead, now)
			}
		}
	}()
}

func isStatusAsked(project *models.CodingProject) bool {
	return project.StatusAskedAt != nil && (project.StatusPostedAt == nil || project.StatusPostedAt.Before(*project.StatusAskedAt))
}

func isStatusDue(project *models.CodingProject, now time.Time) bool {
	return project.StatusAskedAt == nil || now.Sub(*project.StatusAskedAt) >= time.Duration(project.StatusUpdateMinutes)*time.Minute
}

func (self *Team) changeProject(ctx context.Context, project *models.CodingProject, modify func(*models.CodingProject)) {
	if err := self.database.TransactionContext(context.WithoutCancel(ctx), func(tx db.Transaction) error {
		_, err := tx.UpdateCodingProject(project.AgentID, project.ID, func(project *models.CodingProject) error { modify(project); return nil })
		return err
	}); err != nil {
		log.Warningf("cannot note what was done for the coding project %q: %s", project.ProjectName, err)
	}
}

// updateStatus asks a lead for its status when it is time, or posts the answer
// it has given since. A lead that cannot answer gets a card made of what
// TeaNode sees itself.
func (self *Team) updateStatus(ctx context.Context, view *teamView, project *models.CodingProject, lead *TeamSession, now time.Time) {
	if isStatusAsked(project) {
		if project.ReportedAt != nil && project.ReportedAt.After(*project.StatusAskedAt) {
			if project.UploadingPictureAttachmentID == "" || now.Sub(*project.ReportedAt) > pictureWait {
				self.postStatus(ctx, view, project, lead, "")
			}
			return
		}
		said := ""
		if lead != nil {
			said = self.agentTextSince(ctx, project.AgentID, lead, *project.StatusAskedAt, statusMarker)
		}
		if said != "" || lead == nil || lead.HerdrSessionState == computer.HerdrSessionStateAsking || now.Sub(*project.StatusAskedAt) > statusWait {
			self.postStatus(ctx, view, project, lead, said)
		}
		return
	}
	if !isStatusDue(project, now) {
		return
	}
	// Nothing written by any of its sessions since the last card: the card
	// would say the same again.
	if project.StatusPostedAt != nil {
		isChanged := false
		for _, session := range view.sessionsOf(findProjectIn(view, project)) {
			isChanged = isChanged || (session.LastWrittenAt != nil && session.LastWrittenAt.After(project.StatusPostedAt.Add(time.Minute)))
		}
		if !isChanged {
			return
		}
	}
	if project.ReportedAt != nil && now.Sub(*project.ReportedAt) < reportCurrent && isReportSince(project, project.StatusPostedAt) {
		self.changeProject(ctx, project, func(project *models.CodingProject) { project.StatusAskedAt = &now })
		self.refreshProjectWork(project.AgentID, view)
		self.postStatus(ctx, view, project, lead, "")
		return
	}
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		locked, _, err := tx.LockLeadInbox(project.AgentID, project.ID)
		if err != nil {
			return err
		}
		if locked.StatusUpdateMinutes == 0 || !isStatusDue(locked, now) || isStatusAsked(locked) || isReportSince(locked, project.ReportedAt) {
			return nil
		}
		return tx.CreateLeadMessage(project.AgentID, &models.CodingLeadMessage{ProjectID: project.ID, SenderName: "TeaNode", MessageText: fmt.Sprintf(statusRequest, project.ProjectKey), IsStatusRequest: true, CreatedAt: now})
	}); err != nil {
		log.Warningf("cannot queue status request: %s", err)
		return
	}
	self.refreshProjectWork(project.AgentID, view)
}

// isReportSince says whether the lead reported since a moment, at all for nil.
func isReportSince(project *models.CodingProject, since *time.Time) bool {
	return project.ReportedAt != nil && (since == nil || project.ReportedAt.After(*since))
}

// findProjectIn is the view's own copy of a project.
func findProjectIn(view *teamView, project *models.CodingProject) *models.CodingProject {
	for _, each := range view.projects {
		if each.ID == project.ID {
			return each
		}
	}
	return project
}

// What a status card says besides the lead's own words, in the languages the
// apps are in.
var (
	phraseStatusTitle     = push.Phrase{English: "%s: status", Chinese: "%s：状态", Japanese: "%s：状況"}
	phraseStatusNoLead    = push.Phrase{English: "The lead is not running, so this is what TeaNode sees.", Chinese: "主会话没有运行，以下是 TeaNode 看到的情况。", Japanese: "リードが動いていないため、TeaNode から見える状況です。"}
	phraseStatusAsking    = push.Phrase{English: "The lead is waiting for an answer itself, so this is what TeaNode sees.", Chinese: "主会话正在等待回答，以下是 TeaNode 看到的情况。", Japanese: "リードが回答を待っているため、TeaNode から見える状況です。"}
	phraseStatusSilent    = push.Phrase{English: "The lead has not answered, so this is what TeaNode sees.", Chinese: "主会话没有回答，以下是 TeaNode 看到的情况。", Japanese: "リードから回答がないため、TeaNode から見える状況です。"}
	phraseStatusWorking   = push.Phrase{English: "Working", Chinese: "工作中", Japanese: "作業中"}
	phraseStatusOf        = push.Phrase{English: "%d of %d sessions", Chinese: "%d / %d 个会话", Japanese: "%d / %d セッション"}
	phraseStatusLook      = push.Phrase{English: "Needs a look", Chinese: "需要查看", Japanese: "要確認"}
	phraseStatusQuestions = push.Phrase{English: "Questions for you", Chinese: "等你回答的问题", Japanese: "あなたへの質問"}
	phraseStatusNext      = push.Phrase{English: "Next: %s", Chinese: "接下来：%s", Japanese: "次：%s"}
	phraseStatusOpen      = push.Phrase{English: "Open project", Chinese: "打开项目", Japanese: "プロジェクトを開く"}
)

// postStatus posts a project's status card, in the place of the last one, and
// tells the phones: the person asked for it.
func (self *Team) postStatus(ctx context.Context, view *teamView, project *models.CodingProject, lead *TeamSession, said string) {
	project = findProjectIn(view, project)
	now := time.Now()
	since := now.Add(-changeSinceMost)
	if project.StatusPostedAt != nil && project.StatusPostedAt.After(since) {
		since = *project.StatusPostedAt
	}
	workItems := self.knownProjectWork(project.AgentID, project, view.sessionsOf(project), now.Add(-changeSinceMost))
	var one *TeamProject
	var activity *ProjectActivity
	language := push.LanguageEnglish
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		found, err := tx.GetAgent(project.AgentID)
		if err != nil || found == nil {
			return err
		}
		owner, err := tx.GetUser(found.UserID)
		if err != nil {
			return err
		}
		language = push.PhoneLanguage(self.notices.Language(found, owner))
		questions, err := tx.ListCodingQuestions(project.AgentID, project.ID, models.CodingQuestionWaiting, 0)
		if err != nil {
			return err
		}
		samples, err := tx.ListCodingProjectSamples(project.ID, now.Add(-changeSinceMost))
		if err != nil {
			return err
		}
		activity = activityOf(samples, workItems, now)
		// The Feed only draws counts. Avoid storing every title and link in each card.
		activity.MergedItems = nil
		one = self.teamProjectOf(view, project, questions, midnightOf(owner, now))
		return fillProgressChange(tx, one, since)
	}); err != nil {
		log.Warningf("cannot read what the status of %q is made of: %s", project.ProjectName, err)
		return
	}
	if one == nil {
		return
	}
	layout := projectLayoutOf(one, workItems, activity, since, isReportSince(project, project.StatusPostedAt))
	item, err := statusFeedItem(one, lead, layout, said, language)
	if err != nil {
		log.Warningf("cannot make the status card of %q: %s", project.ProjectName, err)
		return
	}
	if err := self.notices.Post(ctx, project.AgentID, item); err != nil {
		log.Warningf("cannot post the status of %q: %s", project.ProjectName, err)
	}
	self.changeProject(ctx, project, func(project *models.CodingProject) { project.StatusPostedAt = &now })
}

func statusFeedItem(one *TeamProject, lead *TeamSession, layout *ProjectLayout, said, language string) (*models.AgentFeedItem, error) {
	project := one.Project
	body := cutMarked(said, statusCharacters)
	switch {
	case said != "":
		// The lead's own message says it whole.
		layout.HeadlineText, layout.NextText = "", ""
	case layout.HeadlineText != "":
		body = layout.bodyIn(language)
	default:
		reason := phraseStatusSilent
		switch {
		case lead == nil:
			reason = phraseStatusNoLead
		case lead.HerdrSessionState == computer.HerdrSessionStateAsking:
			reason = phraseStatusAsking
		}
		var written strings.Builder
		written.WriteString(reason.In(language))
		for index, session := range one.Sessions {
			if index == 6 {
				break
			}
			if session.HerdrSessionState == computer.HerdrSessionStateWorking || session.TeamAttention != "" {
				progress := ""
				if session.ProgressFraction != nil {
					progress = fmt.Sprintf(" (%.0f%%)", *session.ProgressFraction*100)
				}
				fmt.Fprintf(&written, "\n- **%s**%s: %s", session.SessionName, progress, cutMarked(strings.Join(strings.Fields(models.PlainText(session.LastAgentText)), " "), 140))
			}
		}
		body = written.String()
	}
	facts := []models.FeedFactRow{{FactLabel: phraseStatusWorking.In(language), FactValue: phraseStatusOf.In(language, one.WorkingSessionCount, len(one.Sessions))}}
	if one.AttentionCount > 0 {
		facts = append(facts, models.FeedFactRow{FactLabel: phraseStatusLook.In(language), FactValue: fmt.Sprint(one.AttentionCount)})
	}
	if count := len(one.ShownQuestions) + one.LaterQuestionCount; count > 0 {
		facts = append(facts, models.FeedFactRow{FactLabel: phraseStatusQuestions.In(language), FactValue: fmt.Sprint(count)})
	}
	for _, row := range project.FactRows {
		if len(facts) < models.CodingFactRowsMost {
			facts = append(facts, row)
		}
	}
	encoded, err := json.Marshal(layout)
	if err != nil {
		return nil, err
	}
	media := []models.FeedMedia{}
	if project.PictureAttachmentID != "" {
		media = append(media, models.FeedMedia{FeedMediaKind: models.FeedMediaFile, FileAttachmentID: project.PictureAttachmentID})
	}
	return &models.AgentFeedItem{
		FeedCardLayout: models.FeedLayoutProject, LayoutContent: string(encoded), FeedMedia: media,
		FeedItemKind: models.FeedItemUpdate, FeedSourceKind: models.FeedSourceCodingProject, FeedSourceID: project.ID,
		CoalesceKey: "coding-project-status/" + project.ID, Title: phraseStatusTitle.In(language, project.ProjectName), Body: body, FactRows: facts,
		PictureSymbol: "terminal", FeedUrgency: models.FeedUrgencyNow,
		Choices: []models.FeedChoice{{ChoiceKey: "open", ChoiceLabel: phraseStatusOpen.In(language), ChoiceRole: models.FeedChoiceOpen}},
	}, nil
}

// keepLeadRunning follows a lead whose pane or conversation changed, and opens
// one that is gone again, with its conversation, where it was.
func (self *Team) keepLeadRunning(ctx context.Context, view *teamView, project *models.CodingProject, lead *TeamSession, now time.Time) {
	if lead != nil {
		if lead.PaneID != project.LeadPaneID || (lead.CodingSessionID != "" && lead.CodingSessionID != project.LeadCodingSessionID) || project.LeadMissingSince != nil {
			self.changeProject(ctx, project, func(project *models.CodingProject) {
				project.LeadPaneID, project.LeadMissingSince = lead.PaneID, nil
				if lead.CodingSessionID != "" {
					project.LeadCodingSessionID = lead.CodingSessionID
				}
				project.LeadWorkingDirectory, project.LeadCodingAgentKind = lead.WorkingDirectory, lead.CodingAgentKind
			})
		}
		return
	}
	if project.LeadComputerName == "" || project.LeadCodingSessionID == "" || !view.isAnswering(project.LeadComputerName) {
		return
	}
	if project.LeadMissingSince == nil {
		self.changeProject(ctx, project, func(project *models.CodingProject) { project.LeadMissingSince = &now })
		return
	}
	if now.Sub(*project.LeadMissingSince) < leadGoneAfter {
		return
	}
	attached, err := self.sessions.Computer(project.AgentID, project.LeadComputerName)
	if err != nil || !attached.HasFeature(computer.FeatureCodingTeam) {
		return
	}
	besidePaneId := ""
	if attached.HasFeature(computer.FeatureHerdrOpenBeside) {
		besidePaneId = projectNeighbor(view.sessionsOf(project), attached.Name, project.LeadWorkingDirectory)
	}
	opened, err := askHerdr[computer.HerdrSession](ctx, attached, "herdr_open", &computer.HerdrArguments{
		PaneID:    besidePaneId,
		Directory: project.LeadWorkingDirectory, CodingAgentKind: project.LeadCodingAgentKind, ResumeCodingSessionID: project.LeadCodingSessionID, AgentName: "lead",
	}, 90*time.Second)
	if err != nil {
		log.Warningf("cannot open the lead of %q again on %q: %s", project.ProjectName, project.LeadComputerName, err)
		// Tried again later, not on every tick.
		later := now.Add(leadRetryAfter - leadGoneAfter)
		self.changeProject(ctx, project, func(project *models.CodingProject) { project.LeadMissingSince = &later })
		return
	}
	log.Infof("opened the lead of %q again on %q", project.ProjectName, project.LeadComputerName)
	self.forgetTeamReports(project.AgentID)
	self.changeProject(ctx, project, func(project *models.CodingProject) {
		project.LeadPaneID, project.LeadMissingSince = opened.PaneID, nil
	})
}
