package apigraph

import "github.com/ziyan/teanode/internal/api/v1api/contracts"

// Keep the original names for callers of the assembled endpoint.
type (
	AgentAllowed                      = contracts.AgentAllowed
	AgentBudget                       = contracts.AgentBudget
	AgentCollection                   = contracts.AgentCollection
	AgentFileUpload                   = contracts.AgentFileUpload
	AgentLearnedFact                  = contracts.AgentLearnedFact
	AgentModelEntry                   = contracts.AgentModelEntry
	AgentPricing                      = contracts.AgentPricing
	AgentSource                       = contracts.AgentSource
	AgentToolView                     = contracts.AgentToolView
	AgentTurnView                     = contracts.AgentTurnView
	AgentView                         = contracts.AgentView
	AskAgentArguments                 = contracts.AskAgentArguments
	CreateMailboxAppPasswordArguments = contracts.CreateMailboxAppPasswordArguments
	CreatedAppPassword                = contracts.CreatedAppPassword
	Credential                        = contracts.Credential
	GrantAgentSourceArguments         = contracts.GrantAgentSourceArguments
	MailProgramSettings               = contracts.MailProgramSettings
	RecalledAgentFact                 = contracts.RecalledAgentFact
	RecalledAgentPage                 = contracts.RecalledAgentPage
	SendAgentFileArguments            = contracts.SendAgentFileArguments
	ServiceCapabilities               = contracts.ServiceCapabilities
	ShareAgentAttachmentArguments     = contracts.ShareAgentAttachmentArguments
	SharedCreditUsageView             = contracts.SharedCreditUsageView
	SharedFinanceAccountView          = contracts.SharedFinanceAccountView
	UpdateAgentArguments              = contracts.UpdateAgentArguments
	chatSession                       = contracts.ChatSession
)
