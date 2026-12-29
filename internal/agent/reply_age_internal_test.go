package agent

import (
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/mx"
)

// refusesNothingExchange leaves every refusal to the agent's own rungs.
type refusesNothingExchange struct {
	mx.Exchange
}

func (self *refusesNothingExchange) AutoReplyRefusal(tx db.Transaction, mailbox *models.Mailbox, recipient string, item *models.MailboxItem, mail *models.Mail, now time.Time) (string, error) {
	return "", nil
}

// Sorting that runs late, after an outage, reaches mail that has waited
// days, and the agent does not answer that unasked. A reply being sent was
// held on purpose, and is not refused for the age of the mail.
func TestAnAutoReplyIsNotWrittenToOldMail(test *testing.T) {
	test.Parallel()
	worker := New(&Settings{Exchange: &refusesNothingExchange{}})
	run := &Run{Mailbox: &models.Mailbox{ID: "mailbox-one"}}
	// Scope "list" with nobody on it is the first rung after the age guard
	// that needs no database, so which rung refused says whether the guard did.
	policy := &models.AgentAutoReply{Enabled: true, Scope: "list"}
	insight := &models.MailInsight{NeedsReply: true}
	now := time.Now()
	refusalFor := func(age time.Duration, isAtSend bool) string {
		mail := &models.Mail{ID: "mail-one", Sender: "maria@example.net", ReceivedAt: now.Add(-age)}
		refused, err := worker.replyRefusal(nil, run, policy, mail, nil, "alice@example.com", insight, now, isAtSend)
		if err != nil {
			test.Fatalf("replyRefusal: %s", err)
		}
		return refused
	}
	if refused := refusalFor(time.Hour, false); !strings.Contains(refused, "not on the list") {
		test.Fatalf("mail from an hour ago should reach the policy: %q", refused)
	}
	if refused := refusalFor(3*24*time.Hour, false); !strings.Contains(refused, "too old") {
		test.Fatalf("mail from three days ago should be too old to answer unasked: %q", refused)
	}
	if refused := refusalFor(3*24*time.Hour, true); !strings.Contains(refused, "not on the list") {
		test.Fatalf("a reply being sent is not refused for age: %q", refused)
	}
}
