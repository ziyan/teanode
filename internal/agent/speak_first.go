package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

// The agent speaks first: a turn in the main conversation that nobody
// asked for, to introduce itself, to check what it remembers, or to offer
// an idea. One mechanism for the three, so that they agree on when speaking
// is welcome and the person is not interrupted three times as often.
// docs/planning/agent-speaks-first-execplan.md is the design.

const (
	// speakFirstEvery is how often the sweep looks.
	speakFirstEvery = time.Minute

	// speakFirstQuiet is how long after the person's last message the
	// agent may speak: not in the middle of something.
	speakFirstQuiet = 30 * time.Minute

	// speakFirstAwayIdle is how idle somebody who is away and has never
	// written counts as: long enough for anything that waits for them to be
	// done with what they are doing.
	speakFirstAwayIdle = 24 * time.Hour

	// speakFirstSurfacePrefix begins the surface of a spoken-first turn:
	// "speak_first:idea". The dashboard opens the chat drawer on a turn
	// whose surface begins so.
	speakFirstSurfacePrefix = "speak_first:"

	// askedSuffix ends the subject of a job the person asked for, from the
	// dashboard or the command line, rather than one the sweep queued: the
	// turn is told, so that nothing it said earlier about waiting to be
	// asked keeps it from starting.
	askedSuffix = ":asked"

	// preparedIsAsked is set in what a check-in is handed when the person
	// asked for the turn.
	preparedIsAsked = "isAsked"

	// preparedToldBefore is set in what a check-in is handed by a reason
	// whose check-in marks something as told, to what it was before, so that
	// giveBackClaim can put it back.
	preparedToldBefore = "toldBefore"
)

// The reasons the agent speaks first, which are also the subjects of its
// speak_first jobs.
const (
	SpeakFirstOnboarding  = "onboarding"
	SpeakFirstPhoneTour   = "phone_tour"
	SpeakFirstMemoryCheck = "memory_check"
	SpeakFirstIdea        = "idea"
	SpeakFirstTrip        = "trip"
)

// speakFirstReason is one reason to speak first: when it is due, and what
// the turn is told to do.
type speakFirstReason struct {
	name string

	// canAsk says the turn may put question cards to the person and wait
	// on them, as a conversation with somebody who is there.
	canAsk bool

	// didNothing, when set, says whether a turn begun at started did none
	// of what it was for; it is then nudged once with nudge.
	didNothing func(ctx context.Context, run *Run, started time.Time) (bool, error)
	nudge      string

	// isDue says whether the reason is due now, given the person has been
	// idle for idle. The common rules have already held.
	isDue func(ctx context.Context, tx db.Transaction, agent *models.Agent, owner *models.User, idle time.Duration, now time.Time) (bool, error)

	// prepare, when set, runs before the turn and outside any
	// transaction, for a reason that needs a model to decide whether to
	// speak and about what. It returns what checkIn is handed, or false
	// to say nothing this time.
	prepare func(ctx context.Context, run *Run, now time.Time) (map[string]string, bool, error)

	// feedLines, when set, is what the turn is told when the agent's person
	// has unasked words sent to their feed: it posts a card with the feed
	// tool in a run of its own, and writes nothing in the main conversation.
	// A reason with neither this nor feedCard stays a conversation.
	feedLines string

	// feedCard, when set, makes the card itself, with no turn: for what is
	// already written (an idea). It runs where checkIn runs and has the same
	// effects on the reason's own records.
	feedCard func(ctx context.Context, tx db.Transaction, agent *models.Agent, owner *models.User, now time.Time) (*models.AgentFeedItem, error)

	// giveBackClaim, when set, undoes what checkIn marked as told, for a turn
	// the provider refused for want of allowance before it began: without
	// it the retry would find the subject already told and skip it. It runs
	// in the transaction that puts back when the agent last spoke first.
	giveBackClaim func(tx db.Transaction, agent *models.Agent, prepared map[string]string) error

	// checkIn is the turn's message, given what prepare returned.
	checkIn func(ctx context.Context, tx db.Transaction, agent *models.Agent, owner *models.User, now time.Time, prepared map[string]string) (string, error)
}

// speakFirstReasons is every reason, in the order they are asked: an
// introduction before anything else, then a tour of a phone just connected,
// then a trip about to start, which will not wait, then a memory check, then
// an idea, then the weekly offer to file a pile of mail.
func (self *Agent) speakFirstReasons() []speakFirstReason {
	return []speakFirstReason{self.onboardingReason(), self.phoneTourReason(), self.tripReason(), self.memoryCheckReason(), self.ideaReason(), self.mailOrganizeReason()}
}

func (self *Agent) speakFirstReasonNamed(name string) (speakFirstReason, bool) {
	for _, reason := range self.speakFirstReasons() {
		if reason.name == name {
			return reason, true
		}
	}
	return speakFirstReason{}, false
}

// queueSpeakingFirst queues, for each agent, the first reason to speak that
// is due, when speaking at all is welcome: nothing of this kind already
// queued, no turn running in the main conversation, the person quiet for half
// an hour, and not snoozed. The person need not be looking: what the agent
// says reaches them on their phone (canReachAway), during their day.
func (self *Agent) queueSpeakingFirst(ctx context.Context, now time.Time) {
	if self.settings.Registry == nil {
		return
	}
	hasArrival := self.presence.takeArrival()
	if now.Sub(self.lastSpeak) < speakFirstEvery && !hasArrival {
		return
	}
	if !FeatureAllowed(self.settings.Configuration(), "ask") {
		return
	}
	self.lastSpeak = now
	var agents []*models.Agent
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		agents, err = tx.ListAgents(nil)
		return err
	}); err != nil {
		log.Warningf("cannot list the agents that may speak first: %s", err)
		return
	}
	for _, agent := range agents {
		if !agent.Enabled || agent.OperatorDisabledAt != nil {
			continue
		}
		isPresent, idle := self.presence.isPresent(agent.UserID, now)
		self.lookForTrip(ctx, agent, now)
		if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
			reason, err := self.dueSpeakFirstReason(ctx, tx, agent, !isPresent, idle, now)
			if err != nil || reason == "" {
				return err
			}
			_, err = self.Enqueue(tx, models.AgentJobSpeakFirst, agent.ID, "", reason)
			return err
		}); err != nil {
			log.Warningf("cannot say whether agent %q may speak first: %s", agent.ID, err)
		}
	}
}

// dueSpeakFirstReason is the reason the agent should speak now, or empty.
func (self *Agent) dueSpeakFirstReason(ctx context.Context, tx db.Transaction, agent *models.Agent, isAway bool, idle time.Duration, now time.Time) (string, error) {
	if agent.SpeakFirstSnoozedUntil != nil && now.Before(*agent.SpeakFirstSnoozedUntil) {
		return "", nil
	}
	open, err := tx.CountAgentJobs(&db.AgentJobFilter{
		AgentID:  agent.ID,
		Kinds:    []models.AgentJobKind{models.AgentJobSpeakFirst},
		Statuses: []models.AgentJobStatus{models.AgentJobQueued, models.AgentJobRunning},
	})
	if err != nil || open > 0 {
		return "", err
	}
	spoke, err := tx.LastAgentPersonWordAt(agent.ID)
	if err != nil {
		return "", err
	}
	if spoke != nil && now.Sub(*spoke) < speakFirstQuiet {
		return "", nil
	}
	main, err := personsConversation(tx, agent.ID, "")
	if err != nil {
		return "", err
	}
	if self.isTurnRunning(main.ID) {
		return "", nil
	}
	owner, err := tx.GetUser(agent.UserID)
	if err != nil || owner == nil {
		return "", err
	}
	if isAway {
		isReachable, err := canReachAway(tx, agent.ID)
		if err != nil || !isReachable {
			return "", err
		}
		idle = speakFirstAwayIdle
		if spoke != nil {
			idle = now.Sub(*spoke)
		}
	}
	for _, reason := range self.speakFirstReasons() {
		isDue, err := reason.isDue(ctx, tx, agent, owner, idle, now)
		if err != nil {
			return "", err
		}
		if isDue {
			return reason.name, nil
		}
	}
	return "", nil
}

// canReachAway says what the agent writes reaches the person while they have
// no app or dashboard in front of them: a phone that takes notifications, or a
// chat app. Somebody with neither reads it when they next come, so it waits
// for that, and an account nobody uses costs no model turns.
func canReachAway(tx db.Transaction, agentId string) (bool, error) {
	phones, err := tx.ListAgentPhones(agentId)
	if err != nil {
		return false, err
	}
	for _, phone := range phones {
		if phone.CanBeNotified() && phone.Wants(models.NotificationMessage) {
			return true, nil
		}
	}
	channels, err := tx.ListAgentChannels(agentId)
	if err != nil {
		return false, err
	}
	for _, channel := range channels {
		if channel.Enabled {
			return true, nil
		}
	}
	return false, nil
}

// isTurnRunning says whether a turn is in flight in a conversation, here or
// on another instance.
func (self *Agent) isTurnRunning(conversationId string) bool {
	return self.isTurnRunningHere(conversationId) || self.isTurnRunningElsewhere(conversationId)
}

// isTurnRunningHere says whether a turn is in flight in a conversation on this
// instance.
func (self *Agent) isTurnRunningHere(conversationId string) bool {
	self.runsMutex.Lock()
	defer self.runsMutex.Unlock()
	latest := self.latest[conversationId]
	return latest != nil && !latest.isFinished()
}

// whileNoTurnRuns does work holding the lock Ask starts turns under, when
// no turn is in flight in the conversation, and says whether it did: what
// the work writes into the conversation is then never written between a
// turn's opening message and its answer. The work is kept short, since
// every turn waits on the lock meanwhile.
//
// A turn on another instance is looked for first, outside the lock, so a
// turn it begins meanwhile can still land between; the window is one query.
func (self *Agent) whileNoTurnRuns(conversationId string, work func() error) (bool, error) {
	if self.isTurnRunningElsewhere(conversationId) {
		return false, nil
	}
	self.runsMutex.Lock()
	defer self.runsMutex.Unlock()
	if latest := self.latest[conversationId]; latest != nil && !latest.isFinished() {
		return false, nil
	}
	return true, work()
}

// SpeakFirstNow queues the agent to speak first for a reason now, outside
// the sweep's rules: the person asked, from the dashboard or the command
// line. One already queued or running is left to run.
func (self *Agent) SpeakFirstNow(tx db.Transaction, agent *models.Agent, reason string) error {
	if _, ok := self.speakFirstReasonNamed(reason); !ok {
		return fmt.Errorf("the agent speaks first for %s, %s, %s, %s, %s or %s, not %q", SpeakFirstOnboarding, SpeakFirstPhoneTour, SpeakFirstTrip, SpeakFirstMemoryCheck, SpeakFirstIdea, SpeakFirstMailOrganize, reason)
	}
	open, err := tx.CountAgentJobs(&db.AgentJobFilter{
		AgentID:  agent.ID,
		Kinds:    []models.AgentJobKind{models.AgentJobSpeakFirst},
		Statuses: []models.AgentJobStatus{models.AgentJobQueued, models.AgentJobRunning},
	})
	if err != nil || open > 0 {
		return err
	}
	_, err = self.Enqueue(tx, models.AgentJobSpeakFirst, agent.ID, "", reason+askedSuffix)
	return err
}

// runSpeakFirst takes the turn: in the main conversation, with the
// reason's message marked as the agent's own, and the surface the
// dashboard opens the drawer on.
func (self *Agent) runSpeakFirst(ctx context.Context, run *Run) error {
	isAsked := strings.HasSuffix(run.Job.SubjectID, askedSuffix)
	reason, ok := self.speakFirstReasonNamed(strings.TrimSuffix(run.Job.SubjectID, askedSuffix))
	if !ok {
		return nil
	}
	if !FeatureAllowed(run.Configuration(), "ask") {
		return nil
	}
	if self.operations == nil {
		return fmt.Errorf("no way to act as the person")
	}
	operations, err := self.operations(ctx, run.Owner)
	if err != nil {
		return err
	}
	now := time.Now()
	var prepared map[string]string
	if reason.prepare != nil {
		var isSpeaking bool
		if prepared, isSpeaking, err = reason.prepare(ctx, run, now); err != nil || !isSpeaking {
			return err
		}
	}
	if isAsked {
		if prepared == nil {
			prepared = map[string]string{}
		}
		prepared[preparedIsAsked] = "true"
	}
	var conversation *models.AgentConversation
	var message string
	var card *models.AgentFeedItem
	// previousSpokeFirstAt is what the mark below overwrites, kept to put
	// back when the provider is out of allowance and the turn never began.
	var previousSpokeFirstAt *time.Time
	isFed := wantsFeed(run.Agent) && (reason.feedLines != "" || reason.feedCard != nil)
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if isFed && reason.feedLines != "" {
			// Not the person's conversation: a run of its own, which the card
			// it posts names as its source.
			conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: run.Agent.ID, Kind: models.AgentConversationRun, Title: "Speaking first: " + reason.name, JobID: run.Job.ID, JobKind: string(models.AgentJobSpeakFirst), SubjectID: reason.name, Surface: "schedule", LastAt: time.Now()})
		} else {
			conversation, err = personsConversation(tx, run.Agent.ID, "")
		}
		if err != nil {
			return err
		}
		// Looked at under the agent's row, held until this commits, so that
		// of two runs that both found it due, only one speaks.
		isSpent := false
		if _, err := tx.UpdateAgent(run.Agent.ID, func(found *models.Agent) error {
			isSpent = !isAsked && isSpeakingFirstSpent(found.SpokeFirstAt, run.Job.CreatedAt)
			if found.SpokeFirstAt != nil {
				previous := *found.SpokeFirstAt
				previousSpokeFirstAt = &previous
			}
			return nil
		}); err != nil || isSpent {
			return err
		}
		if isFed && reason.feedCard != nil {
			if card, err = reason.feedCard(ctx, tx, run.Agent, run.Owner, now); err != nil || card == nil {
				return err
			}
			return tx.MarkAgentSpokeFirst(run.Agent.ID, &now, nil, nil)
		}
		if message, err = reason.checkIn(ctx, tx, run.Agent, run.Owner, now, prepared); err != nil || strings.TrimSpace(message) == "" {
			return err
		}
		if isFed {
			message += "\n\n" + reason.feedLines
		}
		// Recorded before the turn rather than after it: a turn that
		// fails half-way still interrupted the person.
		return tx.MarkAgentSpokeFirst(run.Agent.ID, &now, nil, nil)
	}); err != nil {
		return err
	}
	if card != nil {
		card.RunConversationID = ""
		_, _, err := self.PostFeedItem(ctx, &FeedPost{AgentID: run.Agent.ID, Item: card})
		return err
	}
	if strings.TrimSpace(message) == "" {
		return nil
	}
	surface := speakFirstSurfacePrefix + reason.name
	if isFed {
		surface = "schedule"
	}
	// A provider out of allowance refused before the model said anything:
	// the person was not interrupted. The mark is put back, so that the job,
	// run again at the reset, is not taken for one that already spoke (see
	// isSpeakingFirstSpent), and the limit is returned so the queue waits.
	var limitError *llm.LimitError
	hasSaidAnything := false
	took := func(message string) error {
		turn, err := self.Ask(&AskSettings{
			Agent: run.Agent, Owner: run.Owner, Operations: operations, Conversation: conversation,
			Message: message, Surface: surface, Headless: true, CanAsk: reason.canAsk && !isFed,
			UsageKind: string(models.AgentJobSpeakFirst),
		})
		if err != nil {
			return err
		}
		events, unsubscribe := turn.Subscribe()
		defer unsubscribe()
		for event := range events {
			if ctx.Err() != nil {
				turn.Stop()
				break
			}
			if event.Kind == EventToolCall || event.Kind == EventText || event.Kind == EventMessage {
				hasSaidAnything = true
			}
			if event.Kind == EventError {
				log.Warningf("the %s turn of agent %q failed: %s", reason.name, run.Agent.ID, event.Error)
				if limit, isLimit := llm.LimitOf(event.Err); isLimit {
					limitError = limit
				}
			}
		}
		return nil
	}
	started := time.Now()
	err = took(message)
	if err == nil && limitError != nil && !hasSaidAnything {
		if restoreError := run.Database().TransactionContext(context.WithoutCancel(ctx), func(tx db.Transaction) error {
			if reason.giveBackClaim != nil {
				if err := reason.giveBackClaim(tx, run.Agent, prepared); err != nil {
					return err
				}
			}
			return tx.RestoreAgentSpokeFirstAt(run.Agent.ID, previousSpokeFirstAt)
		}); restoreError != nil {
			log.Warningf("cannot put back when agent %q last spoke first: %s", run.Agent.ID, restoreError)
		}
		return limitError
	}
	if err != nil || ctx.Err() != nil || reason.didNothing == nil || isFed {
		return err
	}
	// Once more, when the turn ended having done nothing it was for. A
	// memory check whose history said to wait until asked answered its
	// own check-in with nothing at all, twice, and the person saw the
	// drawer open on silence.
	if didNothing, err := reason.didNothing(ctx, run, started); err != nil || !didNothing {
		return err
	}
	log.Noticef("the %s turn of agent %q did nothing; nudged once", reason.name, run.Agent.ID)
	return took(models.SpeakFirstMarker + " " + reason.nudge)
}

// isSpeakingFirstSpent says a job must not speak after all. The agent spoke
// since the job was queued: a run put back in the queue after a crash, whose
// turn already went out and may be carrying on by itself, would say it a second
// time, and what it says next is often something else, the next idea.
func isSpeakingFirstSpent(spokeFirstAt *time.Time, queuedAt time.Time) bool {
	return spokeFirstAt != nil && !spokeFirstAt.Before(queuedAt)
}

// speakFirstMessage is the start every spoken-first turn's message shares:
// the marker, what this turn is, who wanted it, and when. A turn the
// person asked for says so in place of "nobody asked": told both, the
// model believed the first and declined a check they had just asked for.
func speakFirstMessage(owner *models.User, now time.Time, what string, prepared map[string]string) string {
	who := " Nobody asked for this turn: you are starting the conversation, and what you write is the first thing " + personName(owner) + " reads when they look at the chat. They may not be looking now: it reaches them as a notification, so the first line has to say why it is worth opening."
	if prepared[preparedIsAsked] == "true" {
		who = " " + personName(owner) + " asked for this just now, with the button on their dashboard or by saying so. Whatever was said earlier, or is in the note on the earlier conversation, about waiting until they ask or only going on if they engage, this is them asking: begin now. They are looking at the chat."
	}
	return strings.Join([]string{
		models.SpeakFirstMarker + " " + what + who,
		"",
		"It is " + now.In(Location(owner)).Format("Monday 2 January, 15:04") + " where they are.",
		"",
	}, "\n")
}
