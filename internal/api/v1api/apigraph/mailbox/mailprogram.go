package mailbox

import (
	"context"
	"net"
	"strconv"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
)

// MailProgramQuery is what a person types into a mail program: where this
// server listens for IMAP and for submission. For anyone signed in, since
// it is their own mailbox they are setting up.
type MailProgramQuery interface {
	// Where a mail program connects: hosts and ports for IMAP and SMTP
	GetMailProgramSettings(ctx context.Context) (*contracts.MailProgramSettings, error)
}

func (self *MailboxResolver) GetMailProgramSettings(ctx context.Context) (*contracts.MailProgramSettings, error) {
	if _, err := graphaccess.RequireSignedIn(ctx); err != nil {
		return nil, err
	}
	configuration := self.Config.Current()
	settings := &contracts.MailProgramSettings{
		IMAPHost:       configuration.IMAPHost(),
		IMAPPort:       portOf(":"+configuration.IMAPPort(), 0),
		IMAPSPort:      portOf(":"+configuration.IMAPTLSPort(), 0),
		SubmissionHost: configuration.SubmissionHost(),
		SubmissionPort: portOf(":"+configuration.SubmissionPort(), 587),
	}
	// Where a phone finds the address book and the calendar. The same name
	// the server writes into mail, because that is the one chosen to be the
	// way in from outside -- and with its port, since a deployment reached
	// on one of its own would otherwise be given an address that answers
	// with something else entirely.
	domains, err := api.ContextTransaction(ctx).ListDomains()
	if err != nil {
		return nil, err
	}
	for _, domain := range domains {
		if strings.TrimSpace(domain.LinkHost) == "" {
			continue
		}
		settings.DAVHost = configuration.LinkAuthorityFor(domain, domains)
		break
	}
	return settings, nil
}

// portOf is the port a listen address names, or the fallback when it names
// none or is empty.
func portOf(address string, fallback int) int {
	if address == "" {
		return fallback
	}
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return fallback
	}
	number, err := strconv.Atoi(port)
	if err != nil {
		return fallback
	}
	return number
}
