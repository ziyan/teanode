package apigraph

import mailapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/mail"

func (self *graph) initializeMail() {
	self.MailResolver = &mailapi.MailResolver{
		Database: self.database, Storage: self.storage, DomainsToList: self.domainsToList,
		RequireReadableMail: self.requireReadableMail, RequireAnyPermission: self.requireAnyPermission,
		RequireDomainPermission: self.requireDomainPermission, DomainStillExists: self.domainStillExists,
	}
}

func RemoteImageAddresses(headers []string, body []byte) ([]string, error) {
	return mailapi.RemoteImageAddresses(headers, body)
}

type Attachment = mailapi.Attachment
type ContentQuery = mailapi.ContentQuery
type CountMailsByArguments = mailapi.CountMailsByArguments
type Facet = mailapi.Facet
type GetMailArguments = mailapi.GetMailArguments
type GetMailContentArguments = mailapi.GetMailContentArguments
type GetMailOpensArguments = mailapi.GetMailOpensArguments
type Header = mailapi.Header
type ListMailOpensArguments = mailapi.ListMailOpensArguments
type ListMailsArguments = mailapi.ListMailsArguments
type MailContent = mailapi.MailContent
type MailMutation = mailapi.MailMutation
type MailOpens = mailapi.MailOpens
type MailQuery = mailapi.MailQuery
