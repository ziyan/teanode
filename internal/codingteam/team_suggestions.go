package codingteam

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

type CodingAccountChoice struct {
	AccountKey   string `json:"accountKey"`
	AccountLabel string `json:"accountLabel"`
}

type CodingSuggestion struct {
	SuggestionID           string     `json:"suggestionId"`
	SuggestionKind         string     `json:"suggestionKind"`
	AccountLabel           string     `json:"accountLabel"`
	TargetAccountLabel     string     `json:"targetAccountLabel"`
	ComputerName           string     `json:"computerName"`
	CodingAgentKind        string     `json:"codingAgentKind"`
	SessionNames           []string   `json:"sessionNames"`
	WaitingNames           []string   `json:"waitingNames"`
	PausedNames            []string   `json:"pausedNames"`
	IsUrgent               bool       `json:"isUrgent"`
	IsUsedUp               bool       `json:"isUsedUp"`
	ProjectedAt            *time.Time `json:"projectedAt"`
	ResetsAt               *time.Time `json:"resetsAt"`
	TargetProjectedPercent float64    `json:"targetProjectedPercent"`
	TargetResetsAt         *time.Time `json:"targetResetsAt"`
	WorkingCount           int        `json:"workingCount"`
	IdleCount              int        `json:"idleCount"`
	OpenChangeCount        int        `json:"openChangeCount"`
	WaitingCount           int        `json:"waitingCount"`
	UsedPercent            float64    `json:"usedPercent"`
	CPUUsedPercent         float64    `json:"cpuUsedPercent"`
	MemoryUsedPercent      float64    `json:"memoryUsedPercent"`
	DiskFreeGB             float64    `json:"diskFreeGb"`
	loadReason             string
	accountKey             string
	targetKey              string
	moves                  []*models.CodingAssignment
	retire                 *TeamSession
}

func accountLabel(account *TeamAccount) string {
	label := computer.CodingAgentName(account.CodingAgentKind)
	if account.AccountEmail != "" {
		return label + " " + account.AccountEmail
	}
	return strings.TrimSpace(label + " " + account.PlanName + " " + strings.Join(account.ComputerNames, ", "))
}

func allowedAccounts(view *teamView, project *models.CodingProject) []string {
	if project.AllowedAccountKeys != nil {
		return project.AllowedAccountKeys
	}
	keys := []string{}
	for _, session := range view.sessionsOf(project) {
		if session.AccountKey != "" && !slices.Contains(keys, session.AccountKey) {
			keys = append(keys, session.AccountKey)
		}
	}
	return keys
}

func (self *teamView) rememberAccounts(tx db.Transaction, project *models.CodingProject) error {
	if project.AllowedAccountKeys != nil {
		return nil
	}
	keys := allowedAccounts(self, project)
	if len(keys) == 0 {
		return nil
	}
	saved, err := tx.UpdateCodingProject(project.AgentID, project.ID, func(current *models.CodingProject) error {
		if current.AllowedAccountKeys == nil {
			current.AllowedAccountKeys = keys
		}
		return nil
	})
	if err == nil {
		project.AllowedAccountKeys = saved.AllowedAccountKeys
	}
	return err
}

func (self *CodingSuggestion) measure(machine *TeamComputer) bool {
	health := machine.ComputerHealth
	if !machine.IsAnswering || !machine.areSessionsKnown || machine.IsProgramTooOld || health == nil || health.CPUUsedPercent == nil || health.MemoryUsedBytes == nil || health.MemoryTotalBytes == nil || *health.MemoryTotalBytes <= 0 || len(health.Disks) == 0 {
		return false
	}
	self.CPUUsedPercent = *health.CPUUsedPercent
	if len(machine.ComputerSamples) > 0 {
		totalPercent := 0.0
		for _, sample := range machine.ComputerSamples {
			totalPercent += sample.CPUUsedPercent
		}
		self.CPUUsedPercent = totalPercent / float64(len(machine.ComputerSamples))
	}
	self.MemoryUsedPercent = 100 * float64(*health.MemoryUsedBytes) / float64(*health.MemoryTotalBytes)
	self.DiskFreeGB = math.MaxFloat64
	for _, disk := range health.Disks {
		self.DiskFreeGB = min(self.DiskFreeGB, float64(disk.FreeBytes)/1e9)
	}
	if self.DiskFreeGB < 5 {
		return false
	}
	switch {
	case self.CPUUsedPercent >= 80:
		self.loadReason = fmt.Sprintf("average processor usage is %.0f%%", self.CPUUsedPercent)
	case self.MemoryUsedPercent >= 85:
		self.loadReason = fmt.Sprintf("memory usage is %.0f%%", self.MemoryUsedPercent)
	default:
		self.loadReason = ""
	}
	return self.loadReason == ""
}

func (self *teamView) workingSessionCountSince(accountKey string, since time.Time) int {
	sessionCount := 0
	for _, session := range self.sessions {
		if session.AccountKey != accountKey {
			continue
		}
		if session.HerdrSessionState == computer.HerdrSessionStateWorking ||
			session.LastWrittenAt != nil && session.LastWrittenAt.After(since) ||
			session.LastAgentTextAt != nil && session.LastAgentTextAt.After(since) {
			sessionCount++
		}
	}
	return sessionCount
}

func (self *teamView) sessionPace(account *TeamAccount, window *computer.CodingUsageWindow) (float64, bool) {
	forecast := window.Forecast
	if window.HasReset || window.ResetsAt == nil || forecast == nil || forecast.IsStale || !forecast.ProjectedAt.After(forecast.ObservedAt) {
		return 0, false
	}
	start := window.ResetsAt.Add(-time.Duration(window.WindowMinutes) * time.Minute)
	if cutoff := self.observedAt.Add(-24 * time.Hour); start.Before(cutoff) {
		start = cutoff
	}
	sessionCount := self.workingSessionCountSince(account.AccountKey, start)
	if sessionCount == 0 {
		return 0, false
	}
	return (forecast.ProjectedPercent - window.UsedPercent) / forecast.ProjectedAt.Sub(forecast.ObservedAt).Hours() / float64(sessionCount), true
}

func (self *teamView) medianSessionPace(target *TeamAccount, window *computer.CodingUsageWindow) (float64, bool) {
	var rates []float64
	for _, account := range self.accounts {
		if account.AccountKey == target.AccountKey || account.CodingAgentKind != target.CodingAgentKind {
			continue
		}
		for _, other := range account.UsageWindows {
			if other.WindowMinutes == window.WindowMinutes {
				if rate, ok := self.sessionPace(account, other); ok {
					rates = append(rates, rate)
				}
			}
		}
	}
	if len(rates) == 0 {
		return 0, false
	}
	slices.Sort(rates)
	return (rates[(len(rates)-1)/2] + rates[len(rates)/2]) / 2, true
}

func (self *teamView) fitsAccount(target, source *TeamAccount, share float64) (float64, *time.Time, bool) {
	if target.IsUsedUp || target.UsedUpUntil != nil {
		return 0, nil, false
	}
	highest := 0.0
	var reset *time.Time
	for _, window := range target.UsageWindows {
		if window.ResetsAt == nil {
			return 0, nil, false
		}
		resetsAt := *window.ResetsAt
		projected := window.UsedPercent
		switch {
		case window.HasReset:
			if window.WindowMinutes <= 0 {
				return 0, nil, false
			}
			projected = 0
			period := time.Duration(window.WindowMinutes) * time.Minute
			resetsAt = resetsAt.Add((self.observedAt.Sub(resetsAt)/period + 1) * period)
		case window.Forecast == nil || window.Forecast.IsStale:
			if target.UsageObservedAt == nil || self.workingSessionCountSince(target.AccountKey, *target.UsageObservedAt) > 0 {
				return 0, nil, false
			}
		case source != nil && window.Forecast.ProjectedAt.Before(resetsAt):
			return 0, nil, false
		default:
			projected = window.Forecast.ProjectedPercent
		}
		if source != nil {
			rate := 0.0
			for _, other := range source.UsageWindows {
				if other.HasReset || other.WindowMinutes != window.WindowMinutes || other.ResetsAt == nil {
					continue
				}
				if pace := other.Forecast; pace != nil && !pace.IsStale && pace.ProjectedAt.After(pace.ObservedAt) {
					rate = max(rate, (pace.ProjectedPercent-other.UsedPercent)/pace.ProjectedAt.Sub(pace.ObservedAt).Hours())
				} else if source.UsageObservedAt != nil {
					elapsed := source.UsageObservedAt.Sub(other.ResetsAt.Add(-time.Duration(other.WindowMinutes) * time.Minute)).Hours()
					if elapsed > 0 {
						rate = max(rate, other.UsedPercent/elapsed)
					}
				}
			}
			if rate <= 0 {
				return 0, nil, false
			}
			projected += rate * share * resetsAt.Sub(self.observedAt).Hours()
		} else {
			rate, hasPace := self.sessionPace(target, window)
			if !hasPace {
				// An idle account has no ongoing usage to extrapolate.
				if !window.HasReset {
					projected = window.UsedPercent
				}
				rate, hasPace = self.medianSessionPace(target, window)
				if !hasPace && projected >= 50 {
					return 0, nil, false
				}
			}
			projected += rate * resetsAt.Sub(self.observedAt).Hours()
			if projected > 90 {
				return 0, nil, false
			}
		}
		if projected > 100 {
			return 0, nil, false
		}
		if reset == nil || projected > highest {
			highest, reset = projected, &resetsAt
		}
	}
	return highest, reset, reset != nil
}

func canOpenOn(view *teamView, project *models.CodingProject, account *TeamAccount, machine *TeamComputer) bool {
	if !slices.Contains(account.ComputerNames, machine.ComputerName) || !slices.Contains(allowedAccounts(view, project), account.AccountKey) {
		return false
	}
	// Opening a tool on a computer cannot choose between two sign-ins.
	for _, other := range view.accounts {
		if other != account && other.CodingAgentKind == account.CodingAgentKind && slices.Contains(other.ComputerNames, machine.ComputerName) {
			return false
		}
	}
	return slices.ContainsFunc(view.sessionsOf(project), func(session *TeamSession) bool {
		return session.ComputerName == machine.ComputerName && session.WorkingDirectory != ""
	})
}

func sourceLimit(account *TeamAccount, now time.Time) *computer.CodingUsageWindow {
	for _, window := range account.UsageWindows {
		if window.HasReset {
			continue
		}
		if account.IsUsedUp && window.UsedPercent >= 100 {
			return window
		}
		if forecast := window.Forecast; forecast != nil && forecast.IsFirst && !forecast.IsStale && window.ResetsAt != nil && forecast.ProjectedAt.Before(*window.ResetsAt) && !forecast.ProjectedAt.After(now.Add(24*time.Hour)) {
			return window
		}
	}
	return nil
}

func (self *teamView) moveSuggestion(base CodingSuggestion, account *TeamAccount, limit *computer.CodingUsageWindow, requestedId string) *CodingSuggestion {
	base.SuggestionKind = "move"
	base.accountKey, base.AccountLabel = account.AccountKey, accountLabel(account)
	base.UsedPercent, base.IsUrgent, base.IsUsedUp = limit.UsedPercent, limit.UsedPercent >= 95, account.IsUsedUp
	base.ResetsAt = limit.ResetsAt
	if limit.Forecast != nil {
		base.ProjectedAt = &limit.Forecast.ProjectedAt
	}
	var active []*TeamSession
	for _, session := range self.sessions {
		if session.AccountKey != account.AccountKey {
			continue
		}
		if session.HerdrSessionState == computer.HerdrSessionStateIdle && !session.IsLead && session.CodingGoalState != computer.CodingGoalStateActive {
			base.PausedNames = append(base.PausedNames, session.SessionName)
		} else {
			active = append(active, session)
		}
	}
	slices.SortStableFunc(active, func(left, right *TeamSession) int {
		priority := func(session *TeamSession) int {
			if session.IsLead {
				return 0
			}
			if session.HerdrSessionState == computer.HerdrSessionStateWorking {
				return 1
			}
			return 2
		}
		return priority(left) - priority(right)
	})
	best := base
	for _, session := range active {
		best.WaitingNames = append(best.WaitingNames, session.SessionName)
	}
	for _, target := range self.accounts {
		if target == account || self.reservedAccounts[target.AccountKey] {
			continue
		}
		for _, machine := range self.computers {
			candidate := base
			// Only an already requested move can wait for a busy computer.
			if !candidate.measure(machine) && (requestedId == "" || candidate.loadReason == "") {
				continue
			}
			candidate.ComputerName = machine.ComputerName
			candidate.targetKey, candidate.TargetAccountLabel, candidate.CodingAgentKind = target.AccountKey, accountLabel(target), target.CodingAgentKind
			used := map[*TeamSession]bool{}
			for _, session := range active {
				project := self.projectOf[session]
				percent, reset, fits := self.fitsAccount(target, account, float64(len(candidate.moves)+1)/float64(len(active)))
				if !fits || self.transferring[session] || project == nil || session.CodingSessionID == "" || session.RetiringAssignmentID != "" || session.HerdrSessionState == computer.HerdrSessionStateAsking || !slices.Contains(allowedAccounts(self, project), target.AccountKey) {
					candidate.WaitingNames = append(candidate.WaitingNames, session.SessionName)
					continue
				}
				var destination *TeamSession
				for _, other := range self.sessionsOf(project) {
					if !used[other] && !self.transferring[other] && !self.reserved[other] && other.CodingSessionID != "" && other.CodingAgentKind == target.CodingAgentKind && other.AccountKey == target.AccountKey && other.ComputerName == machine.ComputerName && !other.IsLead && other.RetiringAssignmentID == "" && other.LastAgentText == "" && other.CodingGoalState != computer.CodingGoalStateActive && other.HerdrSessionState == computer.HerdrSessionStateIdle && other.RunningCommandCount == 0 && other.RunningSubagentCount == 0 {
						destination = other
						break
					}
				}
				if destination == nil && !canOpenOn(self, project, target, machine) {
					candidate.WaitingNames = append(candidate.WaitingNames, session.SessionName)
					continue
				}
				transfer := transferOf(self, session, destination)
				transfer.TargetAgentKind, transfer.TargetAccountKey = target.CodingAgentKind, target.AccountKey
				move := &models.CodingAssignment{AgentID: project.AgentID, ComputerName: machine.ComputerName, SourceComputerName: session.ComputerName, SourcePaneID: session.PaneID, SourcePaneName: session.SessionName, TaskName: strings.Join(strings.Fields(session.SessionName), " "), Transfer: transfer, AssignmentStatus: models.CodingAssignmentWaitingForHandoff}
				if session.CodingGoalState == computer.CodingGoalStateActive {
					move.GoalText = cutMarked(strings.Join(strings.Fields(session.GoalText), " "), goalCharacters)
				}
				if destination != nil {
					move.PaneID, move.PaneName = destination.PaneID, destination.SessionName
					used[destination] = true
				}
				candidate.moves = append(candidate.moves, move)
				candidate.SessionNames = append(candidate.SessionNames, session.SessionName)
				candidate.TargetProjectedPercent, candidate.TargetResetsAt = percent, reset
			}
			if requestedId != "" {
				candidate.identify()
				if candidate.SuggestionID != requestedId {
					continue
				}
			}
			if len(candidate.moves) > len(best.moves) {
				best = candidate
			}
		}
	}
	slices.SortStableFunc(best.moves, func(left, right *models.CodingAssignment) int {
		if left.Transfer.IsLead == right.Transfer.IsLead {
			return 0
		}
		if left.Transfer.IsLead {
			return 1
		}
		return -1
	})
	for index, move := range best.moves {
		move.Transfer.PaceShare = float64(index+1) / float64(len(active))
	}
	return &best
}

func (self *CodingSuggestion) identify() {
	summary := fnv.New64a()
	_, _ = fmt.Fprintf(summary, "%q %q %q %q", self.SuggestionKind, self.accountKey, self.targetKey, self.ComputerName)
	sessions := make([]string, 0, len(self.moves))
	for _, move := range self.moves {
		sessions = append(sessions, fmt.Sprintf("%q %q", move.SourceComputerName, move.Transfer.SourceSessionID))
	}
	slices.Sort(sessions)
	for _, session := range sessions {
		_, _ = fmt.Fprintf(summary, " %s", session)
	}
	if self.retire != nil {
		_, _ = fmt.Fprintf(summary, " %q %q", self.retire.PaneID, self.retire.CodingSessionID)
	}
	self.SuggestionID = fmt.Sprintf("%s-%x", self.SuggestionKind, summary.Sum64())
}

func (self *CodingSuggestion) dismissalKey() string {
	return fmt.Sprintf("%s-%t-%d", self.SuggestionID, self.IsUrgent, int(self.UsedPercent/10))
}

func (self *teamView) suggestions(page *CodingProjectPage, project *models.CodingProject, open []*models.CodingAssignment, questions []*models.CodingQuestion, requestedId string) {
	page.AllowedAccountKeys = allowedAccounts(self, project)
	page.FreshStartNotice = freshStartNotice(leadOf(project, self.sessions))
	page.AccountChoices = []*CodingAccountChoice{}
	base := CodingSuggestion{SessionNames: []string{}, WaitingNames: []string{}, PausedNames: []string{}}
	sessions := self.sessionsOf(project)
	for _, session := range sessions {
		if session.HerdrSessionState == computer.HerdrSessionStateWorking {
			base.WorkingCount++
		}
		if session.HerdrSessionState == computer.HerdrSessionStateIdle {
			base.IdleCount++
		}
	}
	for _, item := range page.WorkItems {
		if item.TeamWorkState == TeamWorkNotStarted {
			base.WaitingCount++
		}
		if item.IsChange && item.TeamWorkState != TeamWorkMerged {
			base.OpenChangeCount++
		}
	}
	add := func(suggestion *CodingSuggestion) {
		suggestion.identify()
		if !slices.Contains(project.DismissedSuggestions, suggestion.dismissalKey()) {
			page.Suggestions = append(page.Suggestions, suggestion)
		}
	}
	var opening *CodingSuggestion
	hasMove := false
	for _, account := range self.accounts {
		page.AccountChoices = append(page.AccountChoices, &CodingAccountChoice{AccountKey: account.AccountKey, AccountLabel: accountLabel(account)})
		if limit := sourceLimit(account, self.observedAt); limit != nil && slices.ContainsFunc(sessions, func(session *TeamSession) bool { return session.AccountKey == account.AccountKey }) {
			hasMove = true
			if !slices.ContainsFunc(open, func(work *models.CodingAssignment) bool {
				return work.AgentID == project.AgentID && work.Transfer != nil && work.Transfer.SourceAccountKey == account.AccountKey
			}) {
				add(self.moveSuggestion(base, account, limit, requestedId))
			}
			continue
		}
		if base.WaitingCount == 0 || slices.ContainsFunc(open, func(work *models.CodingAssignment) bool {
			return work.Transfer != nil && work.Transfer.TargetAccountKey == account.AccountKey
		}) {
			continue
		}
		projected, reset, ok := self.fitsAccount(account, nil, 0)
		if !ok || opening != nil && projected >= opening.TargetProjectedPercent {
			continue
		}
		for _, machine := range self.computers {
			candidate := base
			if !candidate.measure(machine) || !canOpenOn(self, project, account, machine) {
				continue
			}
			candidate.SuggestionKind, candidate.accountKey, candidate.AccountLabel = "open", account.AccountKey, accountLabel(account)
			candidate.ComputerName, candidate.CodingAgentKind = machine.ComputerName, account.CodingAgentKind
			candidate.TargetAccountLabel = candidate.AccountLabel
			candidate.TargetProjectedPercent, candidate.TargetResetsAt = projected, reset
			for _, window := range account.UsageWindows {
				if !window.HasReset && (candidate.ResetsAt == nil || candidate.UsedPercent < window.UsedPercent) {
					candidate.UsedPercent, candidate.ResetsAt = window.UsedPercent, window.ResetsAt
				}
			}
			if candidate.ResetsAt == nil {
				candidate.ResetsAt = reset
			}
			opening = &candidate
			break
		}
	}
	if opening != nil && !hasMove {
		add(opening)
	}
	if base.WaitingCount == 0 && !hasMove && !page.IsWorkTruncated && len(page.WorkFailures) == 0 {
		for _, session := range sessions {
			if self.transferring[session] || session.IsLead || session.RetiringAssignmentID != "" || !isSessionDone(project.AgentID, session, open, questions, self.observedAt) || slices.ContainsFunc(page.WorkItems, func(item *TeamWorkItem) bool {
				return item.IsChange && item.TeamWorkState != TeamWorkMerged && item.PaneID == session.PaneID && item.ComputerName == session.ComputerName
			}) {
				continue
			}
			candidate := base
			candidate.SuggestionKind, candidate.retire, candidate.ComputerName = "retire", session, session.ComputerName
			candidate.CodingAgentKind = session.CodingAgentKind
			for _, machine := range self.computers {
				if machine.ComputerName == session.ComputerName {
					candidate.measure(machine)
				}
			}
			candidate.SessionNames = []string{session.SessionName}
			add(&candidate)
			break
		}
	}
	if len(page.Suggestions) == 0 {
		base.SuggestionKind = "none"
		add(&base)
	}
}

func (self *Team) ApplyCodingSuggestion(ctx context.Context, agentId, projectId, suggestionId string, isDismissed bool) (bool, error) {
	self.assignMutex.Lock()
	defer self.assignMutex.Unlock()
	self.forgetTeamReports(agentId)
	page, err := self.readCodingProjectPage(ctx, agentId, projectId, nil, false, suggestionId)
	if err != nil {
		return false, err
	}
	project := page.TeamProject.Project
	for _, suggestion := range page.Suggestions {
		if suggestion.SuggestionID != suggestionId || suggestion.SuggestionKind == "none" {
			continue
		}
		if isDismissed {
			err = self.database.TransactionContext(ctx, func(tx db.Transaction) error {
				_, err := tx.UpdateCodingProject(agentId, project.ID, func(current *models.CodingProject) error {
					keys := append(current.DismissedSuggestions, suggestion.dismissalKey())
					current.DismissedSuggestions = keys[max(0, len(keys)-50):]
					return nil
				})
				return err
			})
			return err == nil, err
		}
		switch suggestion.SuggestionKind {
		case "open":
			_, err = self.OpenCodingSession(ctx, agentId, &CodingOpen{ProjectID: project.ID, CodingAgentKind: suggestion.CodingAgentKind, ComputerName: suggestion.ComputerName})
		case "retire":
			_, err = self.RetireCodingSession(ctx, agentId, suggestion.ComputerName, suggestion.retire.PaneID, "")
		case "move":
			if len(suggestion.moves) == 0 {
				return false, teamRefusal("no safe destination is available")
			}
			err = self.database.TransactionContext(ctx, func(tx db.Transaction) error {
				previous := ""
				for _, move := range suggestion.moves {
					current, _, err := tx.LockLeadInbox(agentId, move.Transfer.ProjectID)
					if err != nil {
						return err
					}
					if current.AllowedAccountKeys != nil && !slices.Contains(current.AllowedAccountKeys, move.Transfer.TargetAccountKey) {
						return teamRefusal("the allowed accounts changed")
					}
					move.Transfer.PreviousAssignmentID = previous
					created, err := tx.CreateCodingAssignment(move)
					if err != nil {
						return err
					}
					previous = created.ID
				}
				return nil
			})
		}
		return err == nil, err
	}
	return false, teamRefusal("the figures changed. Refresh the project before acting")
}
