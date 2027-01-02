package codingteam

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// Sessions told of what they wait for. A session that waits by looking again
// and again spends its plan on it; here the tick looks, and types one line into
// the session when there is news.
//
// Two sessions that watched each other would wake each other for ever. So only
// a lead is told of every stop, only of its own project's sessions and never of
// itself; any other watch of a session ends with the first news.

const (
	// watchLookEvery is how often what is watched is looked at.
	watchLookEvery = 10 * time.Second

	// The only signed-in computer can be away during an update.
	runRefusalWait = 10 * time.Minute

	// watchBusyGap is how long a watcher at work is left alone between two
	// messages; what happens meanwhile comes together.
	watchBusyGap = 3 * time.Minute

	// watchGoneAfter is how long a session is gone before that is news.
	watchGoneAfter = time.Minute

	watchedTextCharacters = 240

	// codingWatchesMost bounds the watches of one session.
	codingWatchesMost = 50
)

const (
	watchStateWorking          = "working"
	watchStateGone             = "gone"
	watchStateOpen             = "open"
	watchStateMerged           = "merged"
	watchStateClosed           = "closed"
	watchStateConflict         = "conflict"
	watchStateConflictOnce     = "conflict once at "
	watchStateChecksPassedOnce = "checks passed once at "
)

// CodingWatchAsk says who wants to be told of what: a session, a change or run by its
// page, or neither, which is the project the session leads.
type CodingWatchAsk struct {
	CodingSessionID    string
	ComputerName       string
	PaneID             string
	TargetComputerName string
	TargetPaneID       string
	ChangeURL          string
	// IsStopped takes the watch away; with nothing named, every one of the
	// session.
	IsStopped bool
}

// WatchCodingTeam keeps or takes away a watch, and answers with those the
// session has then.
func (self *Team) WatchCodingTeam(ctx context.Context, agentId string, ask *CodingWatchAsk) ([]*models.CodingWatch, error) {
	view, err := self.viewTeamForCaller(ctx, agentId, ask.ComputerName)
	if err != nil {
		return nil, err
	}
	watcher, err := view.caller(ask.ComputerName, ask.PaneID, ask.CodingSessionID)
	if err != nil {
		return nil, err
	}
	watch := &models.CodingWatch{AgentID: agentId, WatcherComputerName: watcher.ComputerName, WatcherPaneID: watcher.PaneID, WatcherCodingSessionID: watcher.CodingSessionID,
		WatcherName: watcher.SessionName, SeenStates: map[string]string{}}
	changeUrl := strings.TrimRight(strings.TrimSpace(ask.ChangeURL), "/")
	isAll := false
	switch {
	case changeUrl != "":
		page := watchPageOf(changeUrl)
		if page == nil {
			return nil, teamRefusal("give the HTTPS page of a pull or merge request, a GitHub Actions run or a GitLab pipeline")
		}
		watch.WatchKind, watch.ChangeURL, watch.TargetName = page.kind, page.address, page.address
		if page.kind == models.CodingWatchRun && !ask.IsStopped && !slices.ContainsFunc(self.sessions.Computers(agentId), canReadRuns) {
			return nil, teamRefusal(updateForRun)
		}
	case strings.TrimSpace(ask.TargetPaneID) != "":
		target, err := view.find(ask.TargetComputerName, ask.TargetPaneID)
		if err != nil {
			return nil, err
		}
		if target == watcher {
			return nil, teamRefusal("a session cannot wait for itself")
		}
		watch.WatchKind, watch.TargetComputerName, watch.TargetPaneID, watch.TargetName = models.CodingWatchSession, target.ComputerName, target.PaneID, target.SessionName
		watch.SeenStates[watchKeyOf(target)] = watchStateOf(target)
	case ask.IsStopped:
		isAll = true
	default:
		project := view.projectOf[watcher]
		if project == nil || !watcher.IsLead {
			return nil, teamRefusal("say what to wait for, a session, pull or merge request, GitHub Actions run or GitLab pipeline; only the lead of a project is told of all its sessions")
		}
		watch.WatchKind, watch.ProjectID, watch.TargetName = models.CodingWatchProject, project.ID, project.ProjectName
		for _, session := range view.sessionsOf(project) {
			watch.SeenStates[watchKeyOf(session)] = watchStateOf(session)
		}
	}
	var kept []*models.CodingWatch
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		all, err := tx.ListCodingWatches(agentId)
		if err != nil {
			return err
		}
		for _, each := range all {
			if !view.ownsWatch(each, watcher) || each.WatchKind == models.CodingWatchGoals || each.WatchKind == models.CodingWatchNote {
				continue
			}
			// The same one again starts from now.
			if isAll || isSameWatch(each, watch) {
				if err := tx.DeleteCodingWatch(agentId, each.ID); err != nil {
					return err
				}
				continue
			}
			kept = append(kept, each)
		}
		if ask.IsStopped {
			return nil
		}
		if len(kept) >= codingWatchesMost {
			return teamRefusal("%s waits for %d things already; stop some first", watcher.SessionName, len(kept))
		}
		created, err := tx.CreateCodingWatch(watch)
		kept = append(kept, created)
		return err
	}); err != nil {
		return nil, err
	}
	if kept == nil {
		kept = []*models.CodingWatch{}
	}
	return kept, nil
}

func isSameWatch(first, second *models.CodingWatch) bool {
	// Older watches kept the query and tab of a pull request.
	if first.WatchKind == models.CodingWatchChange && second.WatchKind == models.CodingWatchChange {
		page := watchPageOf(first.ChangeURL)
		return page != nil && page.address == second.ChangeURL
	}
	return first.WatchKind == second.WatchKind && first.ProjectID == second.ProjectID && first.TargetPaneID == second.TargetPaneID && first.ChangeURL == second.ChangeURL &&
		strings.EqualFold(first.TargetComputerName, second.TargetComputerName)
}

// The lead can clear its conversation before the next tick records the new id.
func (self *teamView) ownsWatch(watch *models.CodingWatch, session *TeamSession) bool {
	if watch.WatchKind == models.CodingWatchProject {
		project := self.projectOf[session]
		return session.IsLead && project != nil && project.ID == watch.ProjectID
	}
	return isWatchOf(watch, session)
}

// isWatchOf says a watch is a session's: of the conversation that asked for it,
// or of its pane when that has none yet.
func isWatchOf(watch *models.CodingWatch, session *TeamSession) bool {
	if !strings.EqualFold(watch.WatcherComputerName, session.ComputerName) {
		return false
	}
	if watch.WatcherCodingSessionID != "" {
		return watch.WatcherCodingSessionID == session.CodingSessionID
	}
	return watch.WatcherPaneID == session.PaneID
}

func watchKeyOf(session *TeamSession) string {
	return session.ComputerName + "/" + session.PaneID
}

// watchStateOf is how a session stands, in a word that changes each time there
// is something to tell: which question it asks, or the moment of the last thing
// it said before it stopped.
func watchStateOf(session *TeamSession) string {
	switch session.HerdrSessionState {
	case computer.HerdrSessionStateAsking:
		if session.Question != nil {
			return "asking " + session.Question.QuestionFingerprint
		}
		return "asking"
	case computer.HerdrSessionStateIdle:
		if session.LastAgentTextAt != nil {
			return "idle " + session.LastAgentTextAt.UTC().Format(time.RFC3339)
		}
		return "idle"
	}
	return watchStateWorking
}

// watchNewsOf is what to tell about a session that stopped.
func watchNewsOf(session *TeamSession) string {
	where := fmt.Sprintf("%s (%s, pane %s)", session.SessionName, session.ComputerName, session.PaneID)
	if session.HerdrSessionState == computer.HerdrSessionStateAsking {
		question := ""
		if session.Question != nil {
			question = ": " + watchedText(session.Question.QuestionText)
		}
		return where + " waits for an answer on its screen" + question
	}
	what := " finished its turn"
	switch session.CodingGoalState {
	case computer.CodingGoalStateMet:
		what = " met its goal"
	case computer.CodingGoalStateFailed:
		what = " says its goal cannot be met"
	case computer.CodingGoalStateActive:
		what = " stopped with its goal unmet"
	}
	said := session.LastAgentText
	if session.CodingGoalState == computer.CodingGoalStateFailed && session.GoalReason != "" {
		said = session.GoalReason
	}
	if said != "" {
		what += ": " + watchedText(said)
	}
	return where + what
}

func watchedText(text string) string {
	return cutMarked(strings.Join(strings.Fields(models.PlainText(text)), " "), watchedTextCharacters)
}

// changeStateOf is how the change that was asked about stands; empty when that
// is not known.
func changeStateOf(change *computer.RepositoryChange) string {
	switch {
	case change == nil:
		return ""
	case change.ChangeState == computer.ChangeStateMerged:
		return watchStateMerged
	case change.ChangeState == computer.ChangeStateClosed:
		return watchStateClosed
	case change.ChangeState != computer.ChangeStateOpen:
		return ""
	case change.HasConflict:
		return watchStateConflict
	case change.ChangeChecksState != "":
		return "checks " + change.ChangeChecksState
	}
	return watchStateOpen
}

func changeNewsOf(changeUrl, state string) string {
	page := watchPageOf(changeUrl)
	if page == nil {
		return ""
	}
	changeUrl = page.address
	switch state {
	case watchStateMerged, watchStateClosed:
		return changeUrl + " is " + state
	case watchStateConflict:
		return changeUrl + " has a conflict with its target branch"
	case "checks " + computer.ChangeChecksPassed:
		return "the checks of " + changeUrl + " passed"
	case "checks " + computer.ChangeChecksFailed:
		return "a check of " + changeUrl + " failed or was cancelled"
	}
	return ""
}

// tellCodingWatchers looks once at what is watched and tells who watches it.
func (self *Team) tellCodingWatchers(ctx context.Context, now time.Time) {
	var watches []*models.CodingWatch
	var owners []db.CodingProjectOwner
	var ready []*models.CodingReady
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if watches, err = tx.ListCodingWatches(""); err != nil {
			return err
		}
		if ready, err = tx.ListCodingReady("", ""); err != nil {
			return err
		}
		owners, err = tx.ListCodingProjectOwners()
		return err
	}); err != nil {
		log.Warningf("cannot read what coding sessions wait for: %s", err)
		return
	}
	byAgent := map[string][]*models.CodingWatch{}
	var agentIds []string
	for _, watch := range watches {
		if !slices.Contains(agentIds, watch.AgentID) {
			agentIds = append(agentIds, watch.AgentID)
		}
		byAgent[watch.AgentID] = append(byAgent[watch.AgentID], watch)
	}
	for _, owner := range owners {
		if !owner.HasLead && now.Sub(self.lastProjectSamples[owner.AgentID]) < projectSampleEvery {
			continue
		}
		if len(byAgent[owner.AgentID]) == 0 {
			agentIds = append(agentIds, owner.AgentID)
		}
	}
	for _, entry := range ready {
		if !slices.Contains(agentIds, entry.AgentID) {
			agentIds = append(agentIds, entry.AgentID)
		}
	}
	for _, agentId := range self.sessions.ComputerAgentIDs() {
		if now.Sub(self.lastProjectSamples[agentId]) >= projectSampleEvery && !slices.Contains(agentIds, agentId) {
			agentIds = append(agentIds, agentId)
		}
	}
	for _, agentId := range agentIds {
		if len(self.sessions.Computers(agentId)) == 0 {
			continue
		}
		view, err := self.viewTeam(ctx, agentId)
		if err != nil {
			log.Warningf("cannot look at the coding sessions of agent %q: %s", agentId, err)
			continue
		}
		self.sampleProjects(ctx, agentId, view, now)
		for _, entry := range ready {
			if entry.AgentID == agentId {
				self.checkReady(ctx, view, entry)
			}
		}
		self.tellWatchersOf(ctx, agentId, view, withGoalWatches(agentId, view, byAgent[agentId]), now)
	}
}

// withGoalWatches is the watches and, for each lead that has none yet, one of
// the goals of its project's sessions. It is kept once there is something to
// note.
func withGoalWatches(agentId string, view *teamView, watches []*models.CodingWatch) []*models.CodingWatch {
	for _, project := range view.projects {
		lead := leadOf(project, view.sessions)
		if lead == nil || !lead.IsLead || view.projectOf[lead] != project {
			continue
		}
		if !slices.ContainsFunc(watches, func(watch *models.CodingWatch) bool {
			return watch.WatchKind == models.CodingWatchGoals && watch.ProjectID == project.ID && isWatchOf(watch, lead)
		}) {
			watches = append(watches, &models.CodingWatch{AgentID: agentId, WatcherComputerName: lead.ComputerName, WatcherPaneID: lead.PaneID, WatcherCodingSessionID: lead.CodingSessionID,
				WatcherName: lead.SessionName, WatchKind: models.CodingWatchGoals, ProjectID: project.ID, TargetName: project.ProjectName, SeenStates: map[string]string{}})
		}
	}
	return watches
}

// watchLook is one look at a watch: how things stand, what there is to tell,
// and whether that was the last of it.
type watchLook struct {
	watch       *models.CodingWatch
	seenStates  map[string]string
	newsLines   []string
	urgentLines []string
	isOver      bool
}

func (self *Team) tellWatchersOf(ctx context.Context, agentId string, view *teamView, watches []*models.CodingWatch, now time.Time) {
	var watchers []*TeamSession
	looksOf := map[*TeamSession][]*watchLook{}
watchLoop:
	for _, watch := range watches {
		for _, project := range view.projects {
			if view.restarts[project.ID] && watch.WatcherComputerName == project.LeadComputerName && watch.WatcherPaneID == project.LeadPaneID {
				continue watchLoop
			}
		}
		var watcher *TeamSession
		for _, session := range view.sessions {
			if !view.ownsWatch(watch, session) {
				continue
			}
			if watcher != nil {
				continue watchLoop
			}
			watcher = session
		}
		if watcher == nil {
			if watch.WatchKind == models.CodingWatchProject || watch.WatchKind == models.CodingWatchGoals {
				continue
			}
			// Its computer answers and it is not there: nobody is left to tell.
			if view.isAnswering(watch.WatcherComputerName) {
				self.keepWatchLook(ctx, agentId, &watchLook{watch: watch, isOver: true}, now)
			}
			continue
		}
		if watch.WatchKind == models.CodingWatchProject {
			if watcher.CodingSessionID == "" && watch.WatcherCodingSessionID != "" {
				continue
			}
			if watch.WatcherCodingSessionID != watcher.CodingSessionID || watch.WatcherPaneID != watcher.PaneID || watch.WatcherComputerName != watcher.ComputerName {
				watch.WatcherComputerName, watch.WatcherPaneID = watcher.ComputerName, watcher.PaneID
				watch.WatcherCodingSessionID, watch.WatcherName = watcher.CodingSessionID, watcher.SessionName
				self.keepWatchLook(ctx, agentId, &watchLook{watch: watch, seenStates: watch.SeenStates}, now)
			}
		}
		if !watcher.IsLead && watcher.HerdrSessionState == computer.HerdrSessionStateAsking {
			continue
		}
		if !watcher.IsLead && watcher.HerdrSessionState == computer.HerdrSessionStateWorking && watch.LastToldAt != nil && now.Sub(*watch.LastToldAt) < watchBusyGap {
			continue
		}
		look := self.lookAtWatch(ctx, agentId, view, watcher, watch, now)
		if look == nil {
			continue
		}
		if len(look.newsLines) == 0 {
			if look.isOver || !maps.Equal(look.seenStates, watch.SeenStates) {
				self.keepWatchLook(ctx, agentId, look, now)
			}
			continue
		}
		if looksOf[watcher] == nil {
			watchers = append(watchers, watcher)
		}
		looksOf[watcher] = append(looksOf[watcher], look)
	}
	for _, watcher := range watchers {
		if project := view.projectOf[watcher]; watcher.IsLead && project != nil {
			if err := self.queueWatchNews(ctx, agentId, project, looksOf[watcher], now); err != nil {
				log.Warningf("cannot queue news for lead: %s", err)
			}
			continue
		}
		var news []string
		for _, look := range looksOf[watcher] {
			for _, each := range look.newsLines {
				if !slices.Contains(news, each) {
					news = append(news, each)
				}
			}
		}
		opening := watchOpening
		isGoalNews := func(look *watchLook) bool { return look.watch.WatchKind == models.CodingWatchGoals }
		if !slices.ContainsFunc(looksOf[watcher], func(look *watchLook) bool { return !isGoalNews(look) && look.watch.WatchKind != models.CodingWatchNote }) {
			opening = leadOpening
		}
		message := opening + " " + strings.Join(news, ". ") + "."
		if len(news) > 1 {
			message = opening + "\n- " + strings.Join(news, "\n- ")
		}
		if slices.ContainsFunc(looksOf[watcher], isGoalNews) {
			message += "\n" + goalAdvice
		}
		// Typed first and noted after: told twice after a crash is better than
		// never.
		if isUncertain, err := self.typeIntoSession(ctx, agentId, watcher.ComputerName, watcher.PaneID, message); err != nil && !isUncertain {
			log.Debugf("cannot tell %s what it waits for yet: %s", watcher.SessionName, err)
			continue
		}
		toldAt := now
		for _, look := range looksOf[watcher] {
			look.watch.LastToldAt = &toldAt
			self.keepWatchLook(ctx, agentId, look, now)
		}
	}
}

// keepWatchLook notes how things stood, or takes a watch away that is over.
func (self *Team) keepWatchLook(ctx context.Context, agentId string, look *watchLook, now time.Time) {
	if err := self.database.TransactionContext(context.WithoutCancel(ctx), func(tx db.Transaction) error {
		return saveWatchLook(tx, agentId, look)
	}); err != nil && !errors.Is(err, db.ErrNotFound) {
		log.Warningf("cannot note what a coding session was told: %s", err)
	}
}

// lookAtWatch compares how things stand with the last look; nil when that
// cannot be said now.
func (self *Team) lookAtWatch(ctx context.Context, agentId string, view *teamView, watcher *TeamSession, watch *models.CodingWatch, now time.Time) *watchLook {
	look := &watchLook{watch: watch, seenStates: map[string]string{}}
	switch watch.WatchKind {
	case models.CodingWatchNote:
		look.newsLines, look.isOver = []string{watch.TargetName}, true
		return look
	case models.CodingWatchRun:
		page := watchPageOf(watch.ChangeURL)
		if page == nil || page.runId == 0 {
			return nil
		}
		work, err := self.readRepositoryWork(ctx, agentId, computer.HerdrArguments{RepositoryURL: page.repositoryUrl, RunID: page.runId}, view.sessions, watch.CreatedAt, now, false)
		switch {
		case errors.Is(err, ErrTeamRefused):
			return look.runRefusal("update", now, updateForRun)
		case err != nil:
			log.Debugf("cannot read how %s stands: %s", watch.ChangeURL, err)
			return nil
		case work.AskedRun == nil:
			return look.runRefusal("update", work.ReadAt, updateForRun)
		case work.AskedRun.IsUnavailable:
			return look.runRefusal("unavailable", work.ReadAt, "cannot be read. Check that it exists and that gh or glab is signed in with access")
		case work.AskedRun.Outcome != "":
			look.newsLines = []string{runNews(page.address, work.AskedRun)}
			look.isOver = true
		}
		// A running workflow clears any earlier refusal.
		return look
	case models.CodingWatchChange:
		repositoryUrl, changeNumber := repositoryOfChange(watch.ChangeURL)
		work, err := self.repositoryWork(ctx, agentId, repositoryUrl, changeNumber, view.sessions, watch.CreatedAt, false)
		if err != nil {
			log.Debugf("cannot read how %s stands: %s", watch.ChangeURL, err)
			return nil
		}
		state := changeStateOf(work.AskedChange)
		if watcher.IsLead && state == watchStateConflict && work.AskedChange.ChangeChecksState == computer.ChangeChecksFailed {
			state = "checks " + computer.ChangeChecksFailed
		}
		if state == "" {
			return nil
		}
		seenState := watch.SeenStates[watch.ChangeURL]
		// Even a new watch can get a conflict cached before the latest push.
		var pendingPrefix string
		switch {
		case state == watchStateConflict:
			pendingPrefix = watchStateConflictOnce
		case state == "checks "+computer.ChangeChecksPassed && seenState != "":
			pendingPrefix = watchStateChecksPassedOnce
		}
		if pendingPrefix != "" && seenState != state {
			if firstReadAtText, isPending := strings.CutPrefix(seenState, pendingPrefix); isPending {
				firstReadAt, err := time.Parse(time.RFC3339Nano, firstReadAtText)
				if err != nil || !work.ReadAt.After(firstReadAt) {
					look.seenStates[watch.ChangeURL] = seenState
					return look
				}
			} else {
				look.seenStates[watch.ChangeURL] = pendingPrefix + work.ReadAt.UTC().Format(time.RFC3339Nano)
				return look
			}
		}
		look.seenStates[watch.ChangeURL] = state
		if state != seenState {
			if news := changeNewsOf(watch.ChangeURL, state); news != "" {
				if work.AskedChange.ChangeChecksState == computer.ChangeChecksFailed {
					look.urgentLines = append(look.urgentLines, news)
				}
				look.newsLines = append(look.newsLines, news)
			}
		}
		look.isOver = state == watchStateMerged || state == watchStateClosed
		return look
	case models.CodingWatchSession:
		target := view.session(watch.TargetComputerName, watch.TargetPaneID)
		key := watch.TargetComputerName + "/" + watch.TargetPaneID
		if target == nil {
			if !view.isAnswering(watch.TargetComputerName) {
				return nil
			}
			maps.Copy(look.seenStates, watch.SeenStates)
			self.lookAtGone(look, key, watch.TargetName, now)
			look.isOver = len(look.newsLines) > 0
			return look
		}
		self.lookAtSession(look, target)
		look.isOver = len(look.newsLines) > 0
		return look
	}
	// A project: only its lead is told, and one that leads no more is not.
	project := view.projectOf[watcher]
	if project == nil || project.ID != watch.ProjectID || !watcher.IsLead {
		look.isOver = true
		return look
	}
	for _, session := range view.sessionsOf(project) {
		switch {
		case session == watcher:
		case watch.WatchKind == models.CodingWatchGoals:
			lookAtGoal(look, session)
		default:
			self.lookAtSession(look, session)
		}
	}
	if watch.WatchKind == models.CodingWatchGoals {
		return look
	}
	// One that was closed is not news to its lead, unless it was at work.
	for key, state := range watch.SeenStates {
		computerName, _, _ := strings.Cut(key, "/")
		if _, isThere := look.seenStates[key]; isThere || key == watchKeyOf(watcher) {
			continue
		}
		if !view.isAnswering(computerName) {
			look.seenStates[key] = state
		} else if state == watchStateWorking || strings.HasPrefix(state, watchStateGone) {
			look.seenStates[key] = state
			self.lookAtGone(look, key, "the session in pane "+key, now)
			if look.seenStates[key] == watchStateGone {
				delete(look.seenStates, key)
			}
		}
	}
	return look
}

func (self *watchLook) runRefusal(kind string, readAt time.Time, explanation string) *watchLook {
	address := self.watch.ChangeURL
	prefix := kind + " once at "
	seen := self.watch.SeenStates[address]
	first, err := time.Parse(time.RFC3339Nano, strings.TrimPrefix(seen, prefix))
	switch {
	case err != nil:
		self.seenStates[address] = prefix + readAt.UTC().Format(time.RFC3339Nano)
	case readAt.Sub(first) < runRefusalWait:
		self.seenStates[address] = seen
	default:
		self.newsLines = []string{address + " " + explanation}
		self.isOver = true
	}
	return self
}

// lookAtSession notes how a session stands, and tells when it stopped since.
func (self *Team) lookAtSession(look *watchLook, session *TeamSession) {
	key, state := watchKeyOf(session), watchStateOf(session)
	look.seenStates[key] = state
	seen, isSeen := look.watch.SeenStates[key]
	if state != watchStateWorking && isSeen && state != seen {
		if session.HerdrSessionState == computer.HerdrSessionStateAsking {
			look.urgentLines = append(look.urgentLines, watchNewsOf(session))
		}
		look.newsLines = append(look.newsLines, watchNewsOf(session))
	}
}

// goalAdvice ends what a lead is told of goals: the person is not asked to put
// them right.
const goalAdvice = "The person is not shown this: put it right yourself. Remove what is in the way, or give the session another goal or instruction with teanode team assign, or clear a goal that is done. Ask the person only what is theirs to decide."

// lookAtGoal tells once of a goal that is blocked or was left, and again when
// that comes after more was said.
func lookAtGoal(look *watchLook, session *TeamSession) {
	if session.LeadAttention == "" {
		return
	}
	state := session.LeadAttention
	if session.LastAgentTextAt != nil {
		state += " " + session.LastAgentTextAt.UTC().Format(time.RFC3339)
	}
	key := watchKeyOf(session)
	look.seenStates[key] = state
	if look.watch.SeenStates[key] == state {
		return
	}
	if session.HerdrSessionState == computer.HerdrSessionStateAsking {
		look.urgentLines = append(look.urgentLines, watchNewsOf(session))
	}
	look.newsLines = append(look.newsLines, watchNewsOf(session))
}

// lookAtGone tells that a session is gone once it has been for a while: herdr
// loses a pane for a moment as it restarts.
func (self *Team) lookAtGone(look *watchLook, key, name string, now time.Time) {
	since, isGone := strings.CutPrefix(look.seenStates[key], watchStateGone+" ")
	goneAt, err := time.Parse(time.RFC3339, since)
	if !isGone || err != nil {
		look.seenStates[key] = watchStateGone + " " + now.UTC().Format(time.RFC3339)
		return
	}
	if now.Sub(goneAt) >= watchGoneAfter {
		look.seenStates[key] = watchStateGone
		look.newsLines = append(look.newsLines, name+" is gone")
	}
}

// repositoryOfChange is the page of the repository a change is in, and the
// change's number there; empty and zero for another page.
func repositoryOfChange(changeUrl string) (string, int) {
	for _, separator := range []string{"/-/merge_requests/", "/pull/"} {
		if repositoryUrl, after, isChange := strings.Cut(changeUrl, separator); isChange {
			number, _, _ := strings.Cut(after, "/")
			if changeNumber, err := strconv.Atoi(number); err == nil && changeNumber > 0 {
				return repositoryUrl, changeNumber
			}
		}
	}
	return "", 0
}

func saveWatchLook(tx db.Transaction, agentId string, look *watchLook) error {
	if look.watch.ID == "" {
		if look.isOver {
			return nil
		}
		look.watch.SeenStates = look.seenStates
		_, err := tx.CreateCodingWatch(look.watch)
		return err
	}
	if look.isOver {
		return tx.DeleteCodingWatch(agentId, look.watch.ID)
	}
	_, err := tx.UpdateCodingWatch(agentId, look.watch.ID, func(watch *models.CodingWatch) error {
		watch.SeenStates, watch.LastToldAt = look.seenStates, look.watch.LastToldAt
		if watch.WatchKind == models.CodingWatchProject {
			watch.WatcherComputerName, watch.WatcherPaneID = look.watch.WatcherComputerName, look.watch.WatcherPaneID
			watch.WatcherCodingSessionID, watch.WatcherName = look.watch.WatcherCodingSessionID, look.watch.WatcherName
		}
		return nil
	})
	return err
}

func (self *Team) queueWatchNews(ctx context.Context, agentId string, project *models.CodingProject, looks []*watchLook, now time.Time) error {
	return self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		if _, _, err := tx.LockLeadInbox(agentId, project.ID); err != nil {
			return err
		}
		current, err := tx.ListCodingWatches(agentId)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, look := range looks {
			if look.watch.ID == "" {
				if slices.ContainsFunc(current, func(other *models.CodingWatch) bool {
					return other.ProjectID == project.ID && other.WatchKind == look.watch.WatchKind && other.WatcherPaneID == look.watch.WatcherPaneID && other.WatcherComputerName == look.watch.WatcherComputerName && other.WatcherCodingSessionID == look.watch.WatcherCodingSessionID
				}) {
					continue
				}
			} else if !slices.ContainsFunc(current, func(other *models.CodingWatch) bool {
				return other.ID == look.watch.ID && maps.Equal(other.SeenStates, look.watch.SeenStates)
			}) {
				continue
			}
			for _, line := range look.newsLines {
				isUrgent := slices.Contains(look.urgentLines, line)
				if look.watch.WatchKind == models.CodingWatchGoals {
					line += ".\n" + goalAdvice
				}
				if seen[line] {
					continue
				}
				seen[line] = true
				if err := tx.CreateLeadMessage(agentId, &models.CodingLeadMessage{ProjectID: project.ID, SenderName: "TeaNode", MessageText: line, IsUrgent: isUrgent, CreatedAt: now}); err != nil {
					return err
				}
			}
			if err := saveWatchLook(tx, agentId, look); err != nil {
				return err
			}
		}
		return nil
	})
}
