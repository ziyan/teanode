package apigraph

import (
	"fmt"
	"net/mail"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	mailapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/mail"
	routingapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/routing"
	"github.com/ziyan/teanode/internal/models"
)

type (
	DomainQuery                    = routingapi.DomainQuery
	DomainMutation                 = routingapi.DomainMutation
	Domain                         = routingapi.Domain
	Alias                          = routingapi.Alias
	MailServer                     = routingapi.MailServer
	GetDomainArguments             = routingapi.GetDomainArguments
	DomainParameters               = routingapi.DomainParameters
	CreateDomainArguments          = routingapi.CreateDomainArguments
	UpdateDomainArguments          = routingapi.UpdateDomainArguments
	DeleteDomainArguments          = routingapi.DeleteDomainArguments
	DeleteDomainLogoArguments      = routingapi.DeleteDomainLogoArguments
	CheckDomainArguments           = routingapi.CheckDomainArguments
	RegenerateDomainKeyArguments   = routingapi.RegenerateDomainKeyArguments
	DomainLogo                     = routingapi.DomainLogo
	AliasQuery                     = routingapi.AliasQuery
	AliasMutation                  = routingapi.AliasMutation
	ListAliasesArguments           = routingapi.ListAliasesArguments
	MatchAliasesArguments          = routingapi.MatchAliasesArguments
	AliasParameters                = routingapi.AliasParameters
	MailServerParameters           = routingapi.MailServerParameters
	CreateAliasArguments           = routingapi.CreateAliasArguments
	UpdateAliasArguments           = routingapi.UpdateAliasArguments
	DeleteAliasArguments           = routingapi.DeleteAliasArguments
	DeliveryQuery                  = routingapi.DeliveryQuery
	DeliveryMutation               = routingapi.DeliveryMutation
	ListDeliveriesArguments        = routingapi.ListDeliveriesArguments
	GetDeliveryArguments           = routingapi.GetDeliveryArguments
	RetryDeliveryArguments         = routingapi.RetryDeliveryArguments
	ListDeliveriesByMailArguments  = routingapi.ListDeliveriesByMailArguments
	ListPendingDeliveriesArguments = routingapi.ListPendingDeliveriesArguments
	ReportQuery                    = routingapi.ReportQuery
	ReportMutation                 = routingapi.ReportMutation
	ListReportsArguments           = routingapi.ListReportsArguments
	GetReportArguments             = routingapi.GetReportArguments
	SpamQuery                      = routingapi.SpamQuery
	SpamMutation                   = routingapi.SpamMutation
	SpamTrainingResult             = routingapi.SpamTrainingResult
	MarkMailArguments              = routingapi.MarkMailArguments
	ForgetMailArguments            = routingapi.ForgetMailArguments
	LayoutQuery                    = routingapi.LayoutQuery
	LayoutMutation                 = routingapi.LayoutMutation
	ListLayoutsArguments           = routingapi.ListLayoutsArguments
	GetLayoutArguments             = routingapi.GetLayoutArguments
	LayoutTranslationParameters    = routingapi.LayoutTranslationParameters
	LayoutParameters               = routingapi.LayoutParameters
	CreateLayoutArguments          = routingapi.CreateLayoutArguments
	CreateLayoutReturnValue        = routingapi.CreateLayoutReturnValue
	ModifyLayoutArguments          = routingapi.ModifyLayoutArguments
	ModifyLayoutReturnValue        = routingapi.ModifyLayoutReturnValue
	DeleteLayoutArguments          = routingapi.DeleteLayoutArguments
	RenderLayoutArguments          = routingapi.RenderLayoutArguments
	TemplateQuery                  = routingapi.TemplateQuery
	TemplateMutation               = routingapi.TemplateMutation
	ListTemplatesArguments         = routingapi.ListTemplatesArguments
	GetTemplateArguments           = routingapi.GetTemplateArguments
	TemplateTranslationParameters  = routingapi.TemplateTranslationParameters
	TemplateParameters             = routingapi.TemplateParameters
	CreateTemplateArguments        = routingapi.CreateTemplateArguments
	CreateTemplateReturnValue      = routingapi.CreateTemplateReturnValue
	ModifyTemplateArguments        = routingapi.ModifyTemplateArguments
	ModifyTemplateReturnValue      = routingapi.ModifyTemplateReturnValue
	DeleteTemplateArguments        = routingapi.DeleteTemplateArguments
	RenderTemplateArguments        = routingapi.RenderTemplateArguments
	SendQuery                      = routingapi.SendQuery
	GetDomainSubmissionArguments   = routingapi.GetDomainSubmissionArguments
	DomainSubmission               = routingapi.DomainSubmission
	SendMutation                   = routingapi.SendMutation
	AttachmentParameters           = routingapi.AttachmentParameters
	MessageParameters              = routingapi.MessageParameters
	SendMailArguments              = routingapi.SendMailArguments
	SendMailReturnValue            = routingapi.SendMailReturnValue
)

func (self *graph) initializeRouting() {
	self.RoutingResolver = &routingapi.RoutingResolver{
		Database:                self.database,
		Config:                  self.config,
		Storage:                 self.storage,
		Locator:                 self.locator,
		Verifier:                self.verifier,
		Mailer:                  self.mailer,
		MailColumns:             mailapi.MailColumns,
		RequireDomainPermission: self.requireDomainPermission,
		RequireAnyPermission:    self.requireAnyPermission,
		RequireManagement:       self.requireManagement,
		DomainsToList:           self.domainsToList,
		OperatorName:            operatorName,
		ParseAddresses:          parseAddresses,
	}
}

func describeCredential(credential *models.Credential) *Credential {
	return routingapi.DescribeCredential(credential)
}

// parseAddresses accepts each entry as an address or "Name <address>" and
// returns the addresses alone.
func parseAddresses(entries []string) ([]string, error) {
	addresses := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		parsed, err := mail.ParseAddress(entry)
		if err != nil {
			return nil, fmt.Errorf("%w: %q is not an address", api.ErrInvalidArguments, entry)
		}
		addresses = append(addresses, parsed.Address)
	}
	return addresses, nil
}
