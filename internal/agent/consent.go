package agent

import (
	"context"
	"errors"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// ErrAIConsentRequired says the person has not agreed that their assistant
// may send what it works with to an AI provider. It is returned before any
// model is asked, so nothing of theirs has left the server when it is seen.
// The clients show the consent screen when the message begins with
// models.AIConsentRequiredToken.
var ErrAIConsentRequired = errors.New(models.AIConsentRequiredToken + ": allow the assistant to send your data to its AI provider first, in Settings")

// aiConsentRecheckAfter is how long a background job of somebody who has not
// agreed waits before it is looked at again. Consent given in the meantime
// lets it run at the next look; a minute is how long mailboxes switched off
// wait too.
const aiConsentRecheckAfter = time.Minute

// aiConsentWaiting is the deferral of a job whose owner has not agreed. It
// is not a failure and not worth a line in the log every minute for every
// queued job, so it is a Deferral that isQuietDeferral recognizes.
type aiConsentWaiting struct{ deferral *Deferral }

func (self *aiConsentWaiting) Error() string { return self.deferral.Error() }
func (self *aiConsentWaiting) Unwrap() error { return self.deferral }

// waitForAIConsent is what a job of somebody who has not agreed returns
// instead of running.
func waitForAIConsent(now time.Time) error {
	return &aiConsentWaiting{deferral: &Deferral{Until: now.Add(aiConsentRecheckAfter), Reason: "waiting for the person to agree to the AI provider"}}
}

// isExemptFromAIConsent says a kind of job calls no model: a reply the
// person already approved is sent as written.
func isExemptFromAIConsent(kind models.AgentJobKind) bool {
	return kind == models.AgentJobSend
}

// HasAIConsent says whether the person agreed to what their assistant sends
// to an AI provider. Every path that would call a model for them asks here
// first: Ask for turns, the worker for background jobs, and the few calls
// made on a request (a drafted reply, a search by meaning, a voice message).
//
// The person agreed to the services the configuration names, not to AI in
// general: an operator who adds one asks everybody again, and until they
// answer nothing is sent to any of them. A configuration with none asks
// nobody.
func HasAIConsent(user *models.User, configuration *config.Agent) bool {
	return user.HasAgreedTo(configuration.ConsentProviderKeys())
}

// hasAIConsentOf reads the person's agreement as it stands now, for the calls
// made on a request, which are handed an agent and not the person.
func (self *Agent) hasAIConsentOf(ctx context.Context, userId string) (bool, error) {
	var user *models.User
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		user, err = tx.GetUser(userId)
		return err
	}); err != nil {
		return false, err
	}
	return HasAIConsent(user, &self.settings.Configuration().Agent), nil
}

// hasAIConsentOfAgent is hasAIConsentOf for the person an agent belongs to.
// A row that cannot be read is no agreement: nothing is sent on a guess.
func (self *Agent) hasAIConsentOfAgent(ctx context.Context, agentId string) bool {
	var user *models.User
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		found, err := tx.GetAgent(agentId)
		if err != nil || found == nil {
			return err
		}
		user, err = tx.GetUser(found.UserID)
		return err
	}); err != nil {
		log.Warningf("cannot read whether the person of agent %s agreed to the AI provider: %s", agentId, err)
		return false
	}
	return HasAIConsent(user, &self.settings.Configuration().Agent)
}

// HasAgreed is HasAIConsent against the configuration this agent runs on, for
// the callers that hold the agent and not its configuration.
func (self *Agent) HasAgreed(user *models.User) bool {
	return HasAIConsent(user, &self.settings.Configuration().Agent)
}
