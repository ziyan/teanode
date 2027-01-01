package apigraph

import (
	"net/http"

	accountsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/accounts"
	photoapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/photos"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/photo"
)

type (
	UserQuery                      = accountsapi.UserQuery
	UserMutation                   = accountsapi.UserMutation
	User                           = accountsapi.User
	CreateUserArguments            = accountsapi.CreateUserArguments
	UpdateUserArguments            = accountsapi.UpdateUserArguments
	SetUserPasswordArguments       = accountsapi.SetUserPasswordArguments
	DeleteUserArguments            = accountsapi.DeleteUserArguments
	SetUserAvatarArguments         = accountsapi.SetUserAvatarArguments
	RemoveUserAvatarArguments      = accountsapi.RemoveUserAvatarArguments
	CredentialQuery                = accountsapi.CredentialQuery
	CredentialMutation             = accountsapi.CredentialMutation
	CreatedCredential              = accountsapi.CreatedCredential
	CredentialSettings             = accountsapi.CredentialSettings
	GetCredentialSettingsArguments = accountsapi.GetCredentialSettingsArguments
	ListCredentialsArguments       = accountsapi.ListCredentialsArguments
	CredentialParameters           = accountsapi.CredentialParameters
	CreateCredentialArguments      = accountsapi.CreateCredentialArguments
	UpdateCredentialArguments      = accountsapi.UpdateCredentialArguments
	DeleteCredentialArguments      = accountsapi.DeleteCredentialArguments
	AuditQuery                     = accountsapi.AuditQuery
	ListAuditEventsArguments       = accountsapi.ListAuditEventsArguments
	AuditEventPage                 = accountsapi.AuditEventPage
	GroupQuery                     = accountsapi.GroupQuery
	GroupMutation                  = accountsapi.GroupMutation
	CreateGroupArguments           = accountsapi.CreateGroupArguments
	UpdateGroupArguments           = accountsapi.UpdateGroupArguments
	DeleteGroupArguments           = accountsapi.DeleteGroupArguments
	RoleQuery                      = accountsapi.RoleQuery
	RoleMutation                   = accountsapi.RoleMutation
	PermissionDescription          = accountsapi.PermissionDescription
	CreateRoleArguments            = accountsapi.CreateRoleArguments
	UpdateRoleArguments            = accountsapi.UpdateRoleArguments
	DeleteRoleArguments            = accountsapi.DeleteRoleArguments
)

func (self *graph) initializeAccounts() {
	self.AccountsResolver = &accountsapi.AccountsResolver{
		Database:                self.database,
		Config:                  self.config,
		Storage:                 self.storage,
		Settings:                self.settings,
		Authenticator:           self.authenticator,
		ResolvePrincipal:        self.resolvePrincipal,
		RequireDomainPermission: self.requireDomainPermission,
		IsServiceEnabled:        self.isServiceEnabled,
		PronounArgument:         pronounArgument,
		TranslateCircleError:    translateCircleError,
		OperatorName:            operatorName,
		DescribeCredential:      describeCredential,
		PhotoStore:              func() (*photo.Store, error) { return photoapi.Store(self.PhotoResolver) },
	}
}

func avatarUrl(user *models.User) *string { return accountsapi.AvatarURL(user) }

func (self *graph) avatarView(response http.ResponseWriter, request *http.Request) {
	accountsapi.AvatarView(self.AccountsResolver, response, request)
}
