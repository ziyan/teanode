package apigraph

import (
	"context"
	"net/http"

	identityapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/identity"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializeIdentity() {
	self.IdentityResolver = &identityapi.IdentityResolver{
		Database:            self.database,
		Config:              self.config,
		Authenticator:       self.authenticator,
		Ceremonies:          self.ceremonies,
		RequireAccount:      self.requireAccount,
		RequireMailbox:      self.requireMailbox,
		RequireService:      self.requireService,
		IsServiceEnabled:    self.isServiceEnabled,
		SetupProfileBox:     self.setupProfileBox,
		SetupProfileOrigin:  self.setupProfileOrigin,
		MailSettings:        self.GetMailProgramSettings,
		CreateAppPassword:   self.CreateMailboxAppPassword,
		RemoteAddress:       self.remoteAddress,
		OriginOf:            self.originOf,
		ResolvePrincipal:    self.resolvePrincipal,
		FindAccountByID:     self.findAccountById,
		AvatarURL:           avatarUrl,
		ServiceCapabilities: self.serviceCapabilities,
	}
}

func (self *graph) impersonatorOf(request *http.Request, user *models.User) (*models.User, error) {
	return identityapi.ImpersonatorOf(self.IdentityResolver, request, user)
}

func refuseImpersonation(ctx context.Context, credential string) error {
	return identityapi.RefuseImpersonation(ctx, credential)
}

func hostOnly(hostAndPort string) string { return identityapi.HostOnly(hostAndPort) }

type (
	AIConsentProvider                      = identityapi.AIConsentProvider
	AIConsentQuery                         = identityapi.AIConsentQuery
	AIConsentView                          = identityapi.AIConsentView
	App                                    = identityapi.App
	AppMutation                            = identityapi.AppMutation
	AppQuery                               = identityapi.AppQuery
	ApproveOAuthAuthorizationArguments     = identityapi.ApproveOAuthAuthorizationArguments
	ChangePasswordArguments                = identityapi.ChangePasswordArguments
	CreateDeviceSetupProfileArguments      = identityapi.CreateDeviceSetupProfileArguments
	CreateFirstAccountArguments            = identityapi.CreateFirstAccountArguments
	CreateSyncCredentialArguments          = identityapi.CreateSyncCredentialArguments
	CreateTokenArguments                   = identityapi.CreateTokenArguments
	CreatedDeviceSetupProfile              = identityapi.CreatedDeviceSetupProfile
	CreatedSyncCredential                  = identityapi.CreatedSyncCredential
	CreatedSyncProfile                     = identityapi.CreatedSyncProfile
	CreatedToken                           = identityapi.CreatedToken
	DeletePasskeyArguments                 = identityapi.DeletePasskeyArguments
	DeleteTokenArguments                   = identityapi.DeleteTokenArguments
	DeviceSetupCapabilities                = identityapi.DeviceSetupCapabilities
	DeviceSetupMutation                    = identityapi.DeviceSetupMutation
	DeviceSetupQuery                       = identityapi.DeviceSetupQuery
	DisconnectAppArguments                 = identityapi.DisconnectAppArguments
	FinishPasskeyAssertionArguments        = identityapi.FinishPasskeyAssertionArguments
	FinishPasskeyRegistrationArguments     = identityapi.FinishPasskeyRegistrationArguments
	ImpersonationMutation                  = identityapi.ImpersonationMutation
	ListAppsArguments                      = identityapi.ListAppsArguments
	ListSessionsArguments                  = identityapi.ListSessionsArguments
	ListTokensArguments                    = identityapi.ListTokensArguments
	LoginArguments                         = identityapi.LoginArguments
	OAuthApproval                          = identityapi.OAuthApproval
	OAuthAuthorizationRequest              = identityapi.OAuthAuthorizationRequest
	OAuthConnectCode                       = identityapi.OAuthConnectCode
	OAuthMutation                          = identityapi.OAuthMutation
	OAuthQuery                             = identityapi.OAuthQuery
	PasskeyCeremony                        = identityapi.PasskeyCeremony
	PasskeyMutation                        = identityapi.PasskeyMutation
	PasskeyPolicy                          = identityapi.PasskeyPolicy
	PasskeyQuery                           = identityapi.PasskeyQuery
	ReadOAuthAuthorizationRequestArguments = identityapi.ReadOAuthAuthorizationRequestArguments
	RenameAppArguments                     = identityapi.RenameAppArguments
	RenamePasskeyArguments                 = identityapi.RenamePasskeyArguments
	RevokeSessionArguments                 = identityapi.RevokeSessionArguments
	RevokeSyncCredentialArguments          = identityapi.RevokeSyncCredentialArguments
	SSOProviderInfo                        = identityapi.SSOProviderInfo
	Session                                = identityapi.Session
	SessionMutation                        = identityapi.SessionMutation
	SessionQuery                           = identityapi.SessionQuery
	SessionState                           = identityapi.SessionState
	StartImpersonationArguments            = identityapi.StartImpersonationArguments
	SyncMutation                           = identityapi.SyncMutation
	SyncQuery                              = identityapi.SyncQuery
	Token                                  = identityapi.Token
	TokenMutation                          = identityapi.TokenMutation
	TokenQuery                             = identityapi.TokenQuery
	UpdateTokenArguments                   = identityapi.UpdateTokenArguments
)
