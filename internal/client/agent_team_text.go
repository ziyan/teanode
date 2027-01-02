package client

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/computer"
)

// The team in text: what the command line prints and what an assistant reads.
// One call says everything in a few thousand characters, sessions by the names
// they are called by, questions by the labels that answer them.

const (
	teamLineCharacters     = 110
	teamQuestionCharacters = 400
	teamWorkItemsMost      = 25
)

// oneLine is a text on one line, cut to so many characters.
func oneLine(text string, characters int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= characters {
		return text
	}
	return strings.TrimSpace(string([]rune(text)[:characters-1])) + "…"
}

func ago(at *time.Time, now time.Time) string {
	if at == nil {
		return ""
	}
	return spanText(now.Sub(*at))
}

func spanText(span time.Duration) string {
	switch {
	case span < time.Minute:
		return "under a minute"
	case span < 2*time.Hour:
		return fmt.Sprintf("%d min", int(span.Minutes()))
	case span < 48*time.Hour:
		return fmt.Sprintf("%d h", int(span.Hours()))
	}
	return fmt.Sprintf("%d days", int(span.Hours()/24))
}

func counted(count int, one string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", count, one)
}

var teamAttentionTexts = map[string]string{
	"asking": "WAITS FOR AN ANSWER on its screen", "goal_failed": "NEEDS A LOOK: says its goal cannot be met", "idle_with_goal": "NEEDS A LOOK: stopped with its goal unmet",
	"silent": "NEEDS A LOOK: works, but wrote nothing for a while", "forgotten": "NEEDS A LOOK: idle for over a day", "changes_merged": "NEEDS A LOOK: its work is merged, its goal still open",
}

// CodingTeamText is the whole team.
func CodingTeamText(team *CodingTeam) string {
	var text strings.Builder
	now := team.ObservedAt.In(time.Local)
	fmt.Fprintf(&text, "As of %s.\n", now.Format("Mon 15:04 MST"))
	shownCount := 0
	for _, project := range team.Projects {
		shownCount += len(project.ShownQuestions)
	}
	fmt.Fprintf(&text, "\nQUESTIONS FOR THE PERSON: %d now, %d later\n", shownCount, team.WaitingQuestionCount-shownCount)
	for _, project := range team.Projects {
		for _, question := range project.ShownQuestions {
			text.WriteString("  " + strings.ReplaceAll(CodingQuestionText(question), "\n", "\n  ") + "\n")
		}
		if project.LaterQuestionCount > 0 {
			fmt.Fprintf(&text, "  %s: %d more, held back\n", project.Project.ProjectName, project.LaterQuestionCount)
		}
	}
	text.WriteString("\nACCOUNTS\n")
	for _, account := range team.Accounts {
		text.WriteString("  " + teamAccountText(account, now) + "\n")
	}
	text.WriteString("\nCOMPUTERS\n")
	for _, one := range team.Computers {
		text.WriteString("  " + teamComputerText(one) + "\n")
	}
	for _, project := range team.Projects {
		text.WriteString("\n" + teamProjectHeading(project) + "\n")
		writeSessions(&text, project.Sessions, now)
	}
	if len(team.OtherSessions) > 0 {
		fmt.Fprintf(&text, "\nIN NO PROJECT: %s\n", counted(len(team.OtherSessions), "session"))
		writeSessions(&text, team.OtherSessions, now)
		for _, suggested := range team.SuggestedProjects {
			fmt.Fprintf(&text, "  %s work on %s and are in no project: save a project, say %s, that it belongs to\n", counted(suggested.SessionCount, "session"), suggested.RepositoryMatch, suggested.ProjectName)
		}
	}
	isFirst := true
	for _, assignment := range team.Assignments {
		if assignment.AssignmentStatus == "sent" || assignment.AssignmentStatus == "canceled" {
			continue
		}
		if isFirst {
			text.WriteString("\nWORK ON ITS WAY\n")
			isFirst = false
		}
		text.WriteString("  " + CodingAssignmentText(assignment) + "\n")
	}
	return text.String()
}

func teamAccountText(account *TeamAccount, now time.Time) string {
	name := computer.CodingAgentName(account.CodingAgentKind)
	if account.CodingAgentKind == computer.CodingAgentKindClaude {
		name = "Claude"
	}
	if account.PlanName != "" {
		name += " " + account.PlanName
	}
	parts := []string{name + ", on " + strings.Join(account.ComputerNames, " and ")}
	if account.AccountEmail != "" {
		parts[0] += " (" + account.AccountEmail + ")"
	}
	if len(account.UsageWindows) == 0 {
		parts = append(parts, "usage not known")
	}
	for _, window := range account.UsageWindows {
		span := spanText(time.Duration(window.WindowMinutes) * time.Minute)
		if forecast := window.Forecast; forecast != nil && !forecast.IsStale && window.ResetsAt != nil {
			prediction := fmt.Sprintf("%.0f%% used by reset", forecast.ProjectedPercent)
			if forecast.ProjectedAt.Before(*window.ResetsAt) {
				prediction = "used up about " + forecast.ProjectedAt.In(now.Location()).Format("Mon 15:04")
			}
			if forecast.IsAverage {
				prediction += " (average since start)"
			}
			if forecast.IsWarning {
				prediction = "WARNING: " + prediction
			}
			parts = append(parts, span+" limit "+prediction)
		}
		switch {
		case window.HasReset:
			parts = append(parts, span+" limit has started again")
		case window.ResetsAt != nil:
			parts = append(parts, fmt.Sprintf("%.0f%% left of %s, resets %s", math.Max(0, 100-window.UsedPercent), span, window.ResetsAt.In(now.Location()).Format("Mon 15:04")))
		default:
			parts = append(parts, fmt.Sprintf("%.0f%% left of %s", math.Max(0, 100-window.UsedPercent), span))
		}
	}
	if account.UsageObservedAt != nil && now.Sub(*account.UsageObservedAt) > 2*time.Hour {
		parts = append(parts, "seen "+ago(account.UsageObservedAt, now)+" ago")
	}
	if account.IsUsageLow {
		parts = append(parts, "RUNS OUT SOON")
	}
	return strings.Join(append(parts, counted(account.SessionCount, "session")), "; ")
}

func teamComputerText(one *TeamComputer) string {
	parts := []string{fmt.Sprintf("%s: %d of %s working", one.ComputerName, one.WorkingSessionCount, counted(one.SessionCount, "session"))}
	switch {
	case !one.IsAnswering:
		parts = append(parts, "does not answer now")
	case one.IsProgramTooOld:
		parts = append(parts, "its teanode is too old to say how loaded it is")
	}
	if health := one.ComputerHealth; health != nil {
		if health.CPUUsedPercent != nil {
			parts = append(parts, fmt.Sprintf("processor %.0f%%", *health.CPUUsedPercent))
		}
		if health.LoadAverage != nil {
			parts = append(parts, fmt.Sprintf("load %.1f on %d cores", *health.LoadAverage, health.CoreCount))
		}
		if health.MemoryUsedBytes != nil && health.MemoryTotalBytes != nil {
			parts = append(parts, fmt.Sprintf("memory %d of %d GB", *health.MemoryUsedBytes>>30, *health.MemoryTotalBytes>>30))
		}
		if health.TemperatureCelsius != nil {
			parts = append(parts, fmt.Sprintf("%.0f°C", *health.TemperatureCelsius))
		}
		var disks []string
		for _, disk := range health.Disks {
			disks = append(disks, fmt.Sprintf("%s %d GB", disk.MountPath, disk.FreeBytes>>30))
		}
		if len(disks) > 0 {
			parts = append(parts, "free on "+strings.Join(disks, ", "))
		}
	}
	return strings.Join(parts, "; ")
}

func teamProjectHeading(project *TeamProject) string {
	heading := fmt.Sprintf("%s (%s): %s, %d working", strings.ToUpper(project.Project.ProjectName), project.Project.ProjectKey, counted(len(project.Sessions), "session"), project.WorkingSessionCount)
	if project.AttentionCount > 0 {
		heading += fmt.Sprintf(", %d to look at", project.AttentionCount)
	}
	if project.IsLeadMissing {
		heading += ". ITS LEAD IS NOT RUNNING"
	}
	if project.IsPaused {
		heading += ". PAUSED, the plan is used up"
		if project.PausedUntil != nil {
			heading += " until " + project.PausedUntil.In(time.Local).Format("Mon 15:04")
		}
	}
	for _, row := range project.Project.FactRows {
		heading += fmt.Sprintf(". %s: %s", row.FactLabel, row.FactValue)
	}
	return heading + codingReportText(project)
}

// codingReportText is what the lead reports of its project, on lines of their
// own, and how its changes stand.
func codingReportText(project *TeamProject) string {
	var text strings.Builder
	if project.ProgressFraction != nil {
		fmt.Fprintf(&text, "\n  %.0f%% done", *project.ProgressFraction*100)
		if project.ProgressChange != nil && project.ChangeSinceAt != nil {
			if points := math.Round(*project.ProgressChange * 100); points != 0 {
				fmt.Fprintf(&text, ", %+.0f since %s", points, project.ChangeSinceAt.In(time.Local).Format("Mon 15:04"))
			}
		}
	}
	if headline := project.Project.HeadlineText; headline != "" {
		text.WriteString("\n  " + headline)
	}
	var steps []string
	for _, step := range project.Project.ProjectSteps {
		steps = append(steps, step.StepLabel+" ("+strings.ReplaceAll(step.StepState, "_", " ")+")")
	}
	if len(steps) > 0 {
		text.WriteString("\n  Steps: " + strings.Join(steps, ", "))
	}
	if next := project.Project.NextText; next != "" {
		text.WriteString("\n  Next: " + next)
	}
	if counts := project.ChangeCounts; counts != nil {
		fmt.Fprintf(&text, "\n  %d merged today, %d open, %d failing", counts.MergedTodayCount, counts.OpenCount, counts.FailingCount)
	}
	return text.String()
}

// CodingProjectReportedText is what a project shows after a report.
func CodingProjectReportedText(reported *CodingProjectReported) string {
	project := reported.Project
	parts := []string{}
	if project.HeadlineText != "" {
		parts = append(parts, project.HeadlineText)
	}
	if len(project.ProjectSteps) > 0 {
		parts = append(parts, counted(len(project.ProjectSteps), "step"))
	}
	if project.NextText != "" {
		parts = append(parts, "next: "+project.NextText)
	}
	return project.ProjectName + " shows now: " + strings.Join(parts, "; ") + "\n"
}

func writeSessions(text *strings.Builder, sessions []*TeamSession, now time.Time) {
	for _, session := range sessions {
		text.WriteString("  " + strings.ReplaceAll(TeamSessionText(session, now), "\n", "\n    ") + "\n")
	}
}

// TeamSessionText is one session: what it is called and where, its state, and
// what it last said.
func TeamSessionText(session *TeamSession, now time.Time) string {
	name := session.SessionName
	if session.IsLead {
		name += " (lead)"
	}
	parts := []string{fmt.Sprintf("%s [%s %s] %s", name, session.ComputerName, session.PaneID, session.HerdrSessionState)}
	if attention := teamAttentionTexts[cmp.Or(session.TeamAttention, session.LeadAttention)]; attention != "" {
		parts = append(parts, attention)
	} else if session.HerdrSessionState != "working" && session.LastWrittenAt != nil {
		parts[0] += " for " + ago(session.LastWrittenAt, now)
	}
	if session.RetiringAssignmentID != "" {
		parts = append(parts, "retires once it is done")
	}
	if count := len(session.Changes); count > 0 {
		parts = append(parts, session.Changes[count-1].ChangeURL)
	}
	if session.RunningSubagentCount > 0 {
		parts = append(parts, counted(session.RunningSubagentCount, "agent"))
	}
	if session.RunningCommandCount > 0 {
		commands := counted(session.RunningCommandCount, "command")
		if session.OldestCommandAt != nil && now.Sub(*session.OldestCommandAt) > 10*time.Minute {
			commands += ", longest " + ago(session.OldestCommandAt, now)
		}
		parts = append(parts, commands)
	}
	text := strings.Join(parts, "; ")
	if session.ProgressFraction != nil {
		text += "\n" + CodingProgressText(session, now)
	}
	switch {
	case session.Question != nil:
		text += "\nasks: " + oneLine(session.Question.QuestionText, 2*teamLineCharacters)
	case cmp.Or(session.TeamAttention, session.LeadAttention) == "goal_failed" && session.GoalReason != "":
		text += "\nwhy: " + oneLine(session.GoalReason, 2*teamLineCharacters)
	case session.LastAgentOpeningText != "":
		text += "\n" + oneLine(session.LastAgentOpeningText, teamLineCharacters)
	}
	return text
}

// CodingProgressText is how far a session says it is.
func CodingProgressText(session *TeamSession, now time.Time) string {
	if session.ProgressFraction == nil {
		return "no progress reported"
	}
	const width = 20
	filled := int(*session.ProgressFraction*width + 0.5)
	text := fmt.Sprintf("[%s%s] %.0f%%", strings.Repeat("#", filled), strings.Repeat("-", width-filled), *session.ProgressFraction*100)
	if session.ProgressText != "" {
		text += " " + session.ProgressText
	}
	if session.ProgressReportedAt != nil && now.Sub(*session.ProgressReportedAt) > time.Hour {
		text += ", said " + ago(session.ProgressReportedAt, now) + " ago"
	}
	return text
}

// CodingQuestionText is a question with what answers it.
func CodingQuestionText(question *TeamQuestion) string {
	asked := question.Question
	text := question.QuestionLabel
	if asked.IsUrgent {
		text += " URGENT"
	}
	text += ": " + oneLine(asked.QuestionText, teamQuestionCharacters)
	if asked.QuestionDetail != "" {
		text += "\n  " + oneLine(asked.QuestionDetail, teamQuestionCharacters)
	}
	if len(asked.AnswerOptions) > 0 {
		text += "\n  answers: " + strings.Join(asked.AnswerOptions, " | ")
	}
	if asked.SuggestedAnswer != "" {
		text += "\n  suggested: " + oneLine(asked.SuggestedAnswer, teamQuestionCharacters)
	}
	if asked.AskerName != "" {
		text += "\n  asked by " + asked.AskerName
	}
	if asked.QuestionStatus == "answered" {
		text += "\n  answered from " + asked.AnsweredFrom + ": " + oneLine(asked.AnswerText, teamQuestionCharacters)
		if asked.DeliveredAt == nil && asked.DeliveryError != "" {
			text += "\n  " + asked.DeliveryError
		}
	}
	return text
}

// CodingQuestionsText is a list of them.
func CodingQuestionsText(questions []*TeamQuestion) string {
	if len(questions) == 0 {
		return "no questions here\n"
	}
	var text strings.Builder
	for _, question := range questions {
		text.WriteString(CodingQuestionText(question) + "\n")
	}
	return text.String()
}

// CodingQuestionResultText says what became of a question, and what is next.
func CodingQuestionResultText(result *CodingQuestionResult, done string) string {
	text := result.Question.QuestionLabel + " " + done
	if result.DeliveryText != "" {
		text += "; " + result.DeliveryText
	}
	text += ".\n"
	if result.NextQuestion != nil {
		text += "\nNEXT: " + CodingQuestionText(result.NextQuestion) + "\n"
	} else {
		text += "Nothing else to answer now.\n"
	}
	return text
}

// CodingAssignmentText is work on its way, and how far it is.
func CodingAssignmentText(assignment *CodingAssignment) string {
	if words := map[string]string{"waiting_to_retire": "retires: it is closed once it is done", "retired": "is retired", "retire_failed": "could not be retired: " + assignment.FailureText}[assignment.AssignmentStatus]; words != "" {
		return fmt.Sprintf("%s on %s %s (id %s)", assignment.PaneName, assignment.ComputerName, words, assignment.ID)
	}
	what := assignment.TaskName
	if what == "" {
		what = oneLine(assignment.GoalText+" "+assignment.InstructionText, 80)
	}
	if strings.TrimSpace(what) == "" {
		what = "its goal is cleared"
	}
	status := map[string]string{
		"waiting_for_handoff": "waits for the handoff note of " + assignment.SourcePaneName, "waiting_for_idle": "typed in as soon as the session is idle",
		"sent": "typed in", "failed": "failed: " + assignment.FailureText, "canceled": "canceled",
	}[assignment.AssignmentStatus]
	return fmt.Sprintf("%s, for %s on %s: %s (id %s)", what, assignment.PaneName, assignment.ComputerName, status, assignment.ID)
}

// OpenedCodingSessionText is a session that was opened, and what to call it by.
func OpenedCodingSessionText(opened *OpenedCodingSession) string {
	placement := opened.OpenPlacement
	if placement != "" {
		placement = " (" + placement + ")"
	}
	return fmt.Sprintf("Opened %s on %s, pane %s, in %s%s.", opened.PaneName, opened.ComputerName, opened.PaneID, opened.WorkingDirectory, placement)
}

var teamWorkHeadings = []struct{ state, heading string }{
	{"merging", "MERGING"}, {"open", "OPEN"}, {"in_work", "IN WORK"}, {"not_started", "NOT STARTED"}, {"merged", "MERGED SINCE"},
}

// CodingProjectText is one project whole.
func CodingProjectText(page *CodingProjectPage) string {
	return CodingProjectDetails(page, false)
}

func CodingProjectDetails(page *CodingProjectPage, showWhy bool) string {
	var text strings.Builder
	project := page.TeamProject
	now := time.Now()
	text.WriteString(teamProjectHeading(project) + "\n")
	for _, session := range project.Sessions {
		if session.IsLead && session.LastAgentText != "" {
			fmt.Fprintf(&text, "\nTHE LEAD SAID %s ago:\n%s\n", ago(session.LastAgentTextAt, now), strings.TrimSpace(session.LastAgentText))
		}
	}
	if len(page.MetGoalSessionNames) > 0 {
		fmt.Fprintf(&text, "\nMET THEIR GOAL since %s: %s\n", page.SinceAt.In(time.Local).Format("Mon 15:04"), strings.Join(page.MetGoalSessionNames, ", "))
	}
	for _, item := range page.WorkItems {
		if item.ReadyCommit != "" {
			fmt.Fprintf(&text, "\nREADY TO MERGE  %s at %s\n%s\n", teamWorkItemText(item), ShortCommit(item.ReadyCommit), item.ProofText)
		}
	}
	for _, suggestion := range page.Suggestions {
		text.WriteString(suggestionText(suggestion, showWhy))
	}
	for _, choice := range page.AccountChoices {
		fmt.Fprintf(&text, "  %s (%s) allowed: %t\n", choice.AccountLabel, choice.AccountKey, slices.Contains(page.AllowedAccountKeys, choice.AccountKey))
	}
	if page.FreshStartNotice != "" {
		fmt.Fprintf(&text, "Fresh start: %s\n", page.FreshStartNotice)
	}
	for _, group := range teamWorkHeadings {
		var items []*TeamWorkItem
		for _, item := range page.WorkItems {
			if item.ReadyCommit == "" && item.TeamWorkState == group.state {
				items = append(items, item)
			}
		}
		if len(items) == 0 {
			continue
		}
		heading := group.heading
		if group.state == "merged" {
			heading += " " + page.SinceAt.In(time.Local).Format("Mon 15:04")
		}
		fmt.Fprintf(&text, "\n%s (%d)\n", heading, len(items))
		for index, item := range items {
			if index == teamWorkItemsMost {
				fmt.Fprintf(&text, "  and %d more\n", len(items)-index)
				break
			}
			text.WriteString("  " + teamWorkItemText(item) + "\n")
		}
	}
	if page.Activity != nil && len(page.Activity.MergedAts) > 0 {
		fmt.Fprintf(&text, "\n%d merged in the last 24 hours.\n", len(page.Activity.MergedAts))
		// More recent changes are already under MERGED SINCE.
		shown := 0
		for index, item := range page.Activity.MergedItems {
			if item.MergedAt.After(page.SinceAt) {
				continue
			}
			if shown == 0 {
				text.WriteString("Earlier changes in that day:\n")
			}
			if shown == teamWorkItemsMost {
				fmt.Fprintf(&text, "  and %d more\n", len(page.Activity.MergedItems)-index)
				break
			}
			fmt.Fprintf(&text, "  %s %s %s %s\n", item.MergedAt.Local().Format("Mon 15:04"), item.ItemLabel, oneLine(item.ItemTitle, 90), item.ItemURL)
			shown++
		}
	}
	for _, failure := range page.WorkFailures {
		fmt.Fprintf(&text, "\nWhat is left could not be read: %s\n", failure)
	}
	fmt.Fprintf(&text, "\nQUESTIONS: %d now, %d later\n", len(project.ShownQuestions), project.LaterQuestionCount)
	for _, question := range project.ShownQuestions {
		text.WriteString("  " + strings.ReplaceAll(CodingQuestionText(question), "\n", "\n  ") + "\n")
	}
	text.WriteString("\nSESSIONS\n")
	writeSessions(&text, project.Sessions, now)
	settings := project.Project
	fmt.Fprintf(&text, "Messages to the lead: %d waiting, interval %d min\n", page.LeadWaitingCount, settings.LeadMessageMinutes)
	fmt.Fprintf(&text, "\nSETTINGS: may ask the person: %s; questions at once: %d; status every: %s; keep the lead running: %s; permission prompts: %s; belongs to it: %s\n",
		settings.QuestionAsker, settings.QuestionsShownMost, statusEveryText(settings.StatusUpdateMinutes), yesOrNo(settings.IsLeadKeptRunning),
		strings.ReplaceAll(settings.CommandPromptPolicy, "_", " "), strings.Join(settings.SessionMatches, ", "))
	return text.String()
}

func statusEveryText(minutes int) string {
	if minutes == 0 {
		return "never"
	}
	return spanText(time.Duration(minutes) * time.Minute)
}

func yesOrNo(isYes bool) string {
	if isYes {
		return "yes"
	}
	return "no"
}

func teamWorkItemText(item *TeamWorkItem) string {
	parts := []string{fmt.Sprintf("%s %s %s", item.ItemLabel, oneLine(item.ItemTitle, 90), item.ItemURL)}
	if item.IsDraft {
		parts = append(parts, "draft")
	}
	if item.HasConflict {
		parts = append(parts, "has a conflict")
	}
	if item.ChangeChecksState != "" {
		parts = append(parts, "checks "+item.ChangeChecksState)
	}
	if item.SessionName != "" {
		parts = append(parts, item.SessionName)
	}
	return strings.Join(parts, "; ")
}

// CodingQuestionAskedText says where a question went.
func CodingQuestionAskedText(result *CodingQuestionResult) string {
	if result.IsShown {
		return fmt.Sprintf("Asked as %s; the person is told now. Go on with what does not depend on it: the answer is typed into the session that asked.\n", result.Question.QuestionLabel)
	}
	return fmt.Sprintf("Kept as %s; it waits its turn behind others (%d wait in this project). Go on with what does not depend on it: the answer is typed into the session that asked.\n", result.Question.QuestionLabel, result.WaitingCount)
}

// CodingLeadAskedText says which session was asked.
func CodingLeadAskedText(lead *TeamSession) string {
	text := fmt.Sprintf("Said to %s on %s.", lead.SessionName, lead.ComputerName)
	if lead.HerdrSessionState == "working" {
		text += " It is working and reads it in its turn."
	}
	return text
}

// CodingProjectSettingsText is a project's settings.
func CodingProjectSettingsText(project *CodingProject) string {
	lead := "none"
	if project.LeadPaneID != "" {
		lead = fmt.Sprintf("pane %s on %s", project.LeadPaneID, project.LeadComputerName)
	}
	return fmt.Sprintf("%s (%s). Lead: %s, kept running: %s. Belongs to it: %s. May ask the person: %s. Questions at once: %d. Status every: %s. Lead message interval: %d min. Permission prompts: %s. Common questions: %s.\n",
		project.ProjectName, project.ProjectKey, lead, yesOrNo(project.IsLeadKeptRunning), strings.Join(project.SessionMatches, ", "), project.QuestionAsker, project.QuestionsShownMost,
		statusEveryText(project.StatusUpdateMinutes), project.LeadMessageMinutes, strings.ReplaceAll(project.CommandPromptPolicy, "_", " "), strings.Join(project.CommonQuestions, " | "))
}

// CodingPromptsText is a page of the prompts answered with yes.
func CodingPromptsText(page *CodingPromptPage, zone *time.Location) string {
	if len(page.Prompts) == 0 {
		return "no permission prompt was answered by itself here\n"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%d of %d\n", len(page.Prompts), page.TotalCount)
	for _, prompt := range page.Prompts {
		fmt.Fprintf(&text, "%s  %s on %s: %s\n", prompt.CreatedAt.In(zone).Format("Jan 2 15:04"), prompt.PaneName, prompt.ComputerName, oneLine(prompt.PromptText, 300))
	}
	return text.String()
}

// CodingWatchesText is what a session waits for.
func CodingWatchesText(watches []*CodingWatch) string {
	if len(watches) == 0 {
		return "It waits for nothing now.\n"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "TeaNode types a line into %s when there is news, so end the turn or go on with other work; do not look again and again. It waits for:\n", watches[0].WatcherName)
	for _, watch := range watches {
		switch watch.WatchKind {
		case "project":
			fmt.Fprintf(&text, "- every session of %s: when it stops, asks or is gone\n", watch.TargetName)
		case "session":
			fmt.Fprintf(&text, "- %s on %s: when it next stops, asks or is gone\n", watch.TargetName, watch.TargetComputerName)
		case "run":
			fmt.Fprintf(&text, "- %s: once when it ends, with failed jobs. Watch a rerun again.\n", watch.ChangeURL)
		default:
			fmt.Fprintf(&text, "- %s: when its checks finish, it has a conflict, or it is merged or closed\n", watch.ChangeURL)
		}
	}
	return text.String()
}

func CodingToldText(entry *CodingLeadMessage) string {
	return "Saved for the lead (" + entry.ID + "). Keep working without waiting for an answer.\n"
}

func CodingInboxText(entries []*CodingLeadMessage) string {
	if len(entries) == 0 {
		return "No messages.\n"
	}
	var text strings.Builder
	for _, entry := range entries {
		delivery := "waiting"
		if entry.ToldAt != nil {
			delivery = "told"
		}
		fmt.Fprintf(&text, "%s %s %s (%s)\n%s\n", entry.ID, entry.CreatedAt.Local().Format(time.RFC3339), entry.SenderName, delivery, entry.MessageText)
	}
	return text.String()
}

func ShortCommit(commit string) string {
	return commit[:min(9, len(commit))]
}

func suggestionText(suggestion *CodingSuggestion, showWhy bool) string {
	if suggestion.SuggestionKind == "none" {
		return ""
	}
	var text strings.Builder
	text.WriteString("\n")
	if suggestion.IsUrgent {
		text.WriteString("Urgent. ")
	}
	fmt.Fprintf(&text, "%s  %s", suggestion.SuggestionKind, suggestion.AccountLabel)
	if suggestion.TargetAccountLabel != "" {
		fmt.Fprintf(&text, " to %s", suggestion.TargetAccountLabel)
	}
	if suggestion.ComputerName != "" {
		fmt.Fprintf(&text, "  %s on %s", suggestion.CodingAgentKind, suggestion.ComputerName)
	}
	fmt.Fprintf(&text, "  (%s)\n", suggestion.SuggestionID)
	if suggestion.SuggestionKind == "move" {
		if suggestion.IsUsedUp {
			text.WriteString("  Already used up. No handoff note.")
		} else if suggestion.ProjectedAt != nil {
			fmt.Fprintf(&text, "  Used up about %s.", suggestion.ProjectedAt.Local().Format("Mon 15:04"))
		}
		if suggestion.ResetsAt != nil {
			fmt.Fprintf(&text, " Resets %s.", suggestion.ResetsAt.Local().Format("Mon 15:04"))
		}
		text.WriteString("\n")
	}
	if len(suggestion.SessionNames) > 0 {
		fmt.Fprintf(&text, "  %s\n", strings.Join(suggestion.SessionNames, ", "))
	}
	if len(suggestion.WaitingNames) > 0 {
		fmt.Fprintf(&text, "  Waiting: %s\n", strings.Join(suggestion.WaitingNames, ", "))
	}
	if len(suggestion.PausedNames) > 0 {
		fmt.Fprintf(&text, "  Paused: %s\n", strings.Join(suggestion.PausedNames, ", "))
	}
	if suggestion.TargetResetsAt != nil {
		fmt.Fprintf(&text, "  %s, %.0f%% used by reset %s\n", suggestion.TargetAccountLabel, suggestion.TargetProjectedPercent, suggestion.TargetResetsAt.Local().Format("Mon 15:04"))
	}
	if showWhy {
		fmt.Fprintf(&text, "  Why: %d waiting, %d open changes, %d working, %d idle\n", suggestion.WaitingCount, suggestion.OpenChangeCount, suggestion.WorkingCount, suggestion.IdleCount)
		if suggestion.AccountLabel != "" {
			fmt.Fprintf(&text, "  %.0f%% used\n", suggestion.UsedPercent)
		}
		if suggestion.DiskFreeGB > 0 {
			fmt.Fprintf(&text, "  CPU %.0f%%, memory %.0f%%, %.1f GB free\n", suggestion.CPUUsedPercent, suggestion.MemoryUsedPercent, suggestion.DiskFreeGB)
		}
	}
	return text.String()
}
