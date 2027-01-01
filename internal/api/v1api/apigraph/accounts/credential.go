package accounts

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/util/security"
)

type CredentialQuery interface {
	// List the Credentials that may send mail as a Domain
	ListCredentials(ctx context.Context, arguments ListCredentialsArguments) ([]*contracts.Credential, error)

	// Get the SMTP settings for a Credential, including its password.
	//
	// A separate query rather than fields on Credential, so that showing a
	// list of credentials does not put every password on the wire when
	// nobody asked to see one.
	GetCredentialSettings(ctx context.Context, arguments GetCredentialSettingsArguments) (*CredentialSettings, error)
}

type CredentialMutation interface {
	// Create a Credential and return its username and password. The password
	// is shown only in this reply.
	CreateCredential(ctx context.Context, arguments CreateCredentialArguments) (*CreatedCredential, error)

	// Change a Credential
	UpdateCredential(ctx context.Context, arguments UpdateCredentialArguments) (*contracts.Credential, error)

	// Remove a Credential
	DeleteCredential(ctx context.Context, arguments DeleteCredentialArguments) error
}

// CreatedCredential is a newly created Credential together with the SMTP
// settings to enter into a mail client.
type CreatedCredential struct {
	Credential *contracts.Credential `json:"credential"`

	// Host to connect to
	Host string `json:"host"`

	// Port for submission, which offers STARTTLS
	Port string `json:"port"`

	// SMTP username
	Username string `json:"username"`

	// SMTP password. Derived from the stored key and the server secret, so it
	// can be shown again, but the web UI does not offer that by default.
	Password string `json:"password"`
}

// CredentialSettings is what to enter into a mail client.
type CredentialSettings struct {
	// Host to connect to
	Host string `json:"host"`

	// Port for submission, which offers STARTTLS
	Port string `json:"port"`

	// SMTP username
	Username string `json:"username"`

	// SMTP password. Derived from the stored key and the server secret, so
	// it can be shown again rather than only once.
	Password string `json:"password"`
}

type GetCredentialSettingsArguments struct {
	// ID of the Domain the Credential belongs to
	DomainID string `json:"domainId"`

	// ID of the Credential
	CredentialID string `json:"credentialId"`
}

func (self *AccountsResolver) GetCredentialSettings(ctx context.Context, arguments GetCredentialSettingsArguments) (*CredentialSettings, error) {
	domain, err := self.RequireDomainPermission(ctx, models.PermissionDomainManage, arguments.DomainID)
	if err != nil {
		return nil, err
	}
	credential := domain.FindCredential(arguments.CredentialID)
	if credential == nil {
		return nil, api.ErrNotFound
	}
	username, password, err := security.EncodeCredential(credential.ID, credential.Key, self.Settings.Secret)
	if err != nil {
		return nil, err
	}
	configuration := self.Config.Current()
	return &CredentialSettings{
		Host:     configuration.SubmissionHost(),
		Port:     configuration.SubmissionPort(),
		Username: username,
		Password: password,
	}, nil
}

type ListCredentialsArguments struct {
	// ID of the Domain
	DomainID string `json:"domainId"`
}

func (self *AccountsResolver) ListCredentials(ctx context.Context, arguments ListCredentialsArguments) ([]*contracts.Credential, error) {
	domain, err := self.RequireDomainPermission(ctx, models.PermissionDomainManage, arguments.DomainID)
	if err != nil {
		return nil, err
	}
	credentials := make([]*contracts.Credential, 0, len(domain.Credentials))
	for _, credential := range domain.Credentials {
		credentials = append(credentials, self.DescribeCredential(credential))
	}
	return credentials, nil
}

// CredentialParameters are the settings of a Credential an operator can set.
type CredentialParameters struct {
	// Note naming the device or service that will hold it
	Comment *string `json:"comment"`

	// When set, restricts this Credential to sending as that local part,
	// which limits the damage if it leaks
	Alias *string `json:"alias"`

	// Whether to refuse this Credential without deleting it
	Disabled *bool `json:"disabled"`
}

type CreateCredentialArguments struct {
	// ID of the Domain the Credential may send as
	DomainID string `json:"domainId"`

	CredentialParameters *CredentialParameters `json:"credentialParameters"`
}

func (self *AccountsResolver) CreateCredential(ctx context.Context, arguments CreateCredentialArguments) (*CreatedCredential, error) {
	domain, err := self.RequireDomainPermission(ctx, models.PermissionDomainManage, arguments.DomainID)
	if err != nil {
		return nil, err
	}
	created := &models.Credential{DomainID: domain.ID, Key: generateCredentialKey()}
	if arguments.CredentialParameters != nil {
		applyCredentialParameters(created, arguments.CredentialParameters)
	}
	stored, err := api.ContextTransaction(ctx).CreateCredential(created)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	username, password, err := security.EncodeCredential(stored.ID, stored.Key, self.Settings.Secret)
	if err != nil {
		return nil, err
	}
	configuration := self.Config.Current()
	log.Noticef("%s created a credential for %q", self.OperatorName(ctx), domain.Domain)
	return &CreatedCredential{
		Credential: self.DescribeCredential(stored),
		Host:       configuration.SubmissionHost(),
		Port:       configuration.SubmissionPort(),
		Username:   username,
		Password:   password,
	}, nil
}

type UpdateCredentialArguments struct {
	// ID of the Credential to change
	CredentialID string `json:"credentialId"`

	CredentialParameters *CredentialParameters `json:"credentialParameters"`
}

// requireCredential finds a credential the caller may manage: not found when
// it does not exist or belongs to a domain they may not touch.
func (self *AccountsResolver) requireCredential(ctx context.Context, credentialId string) (*models.Credential, error) {
	if _, err := graphaccess.RequireSignedIn(ctx); err != nil {
		return nil, err
	}
	credential, err := api.ContextTransaction(ctx).GetCredential(credentialId)
	if err != nil {
		return nil, err
	}
	if credential == nil {
		return nil, api.ErrNotFound
	}
	if _, err := self.RequireDomainPermission(ctx, models.PermissionDomainManage, credential.DomainID); err != nil {
		return nil, err
	}
	return credential, nil
}

func (self *AccountsResolver) UpdateCredential(ctx context.Context, arguments UpdateCredentialArguments) (*contracts.Credential, error) {
	if _, err := self.requireCredential(ctx, arguments.CredentialID); err != nil {
		return nil, err
	}
	if arguments.CredentialParameters == nil {
		return nil, api.ErrInvalidArguments
	}
	updated, err := api.ContextTransaction(ctx).UpdateCredential(arguments.CredentialID, func(credential *models.Credential) error {
		// The key is never changed here: the password derives from it, and
		// rotating it silently would break a client that is still using it.
		applyCredentialParameters(credential, arguments.CredentialParameters)
		return nil
	})
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	log.Noticef("%s changed credential %q", self.OperatorName(ctx), updated.ID)
	return self.DescribeCredential(updated), nil
}

type DeleteCredentialArguments struct {
	// ID of the Credential to remove
	CredentialID string `json:"credentialId"`
}

func (self *AccountsResolver) DeleteCredential(ctx context.Context, arguments DeleteCredentialArguments) error {
	credential, err := self.requireCredential(ctx, arguments.CredentialID)
	if err != nil {
		return err
	}
	if err := api.ContextTransaction(ctx).DeleteCredential(credential.ID); err != nil {
		return graphaccess.TranslateError(err)
	}
	log.Noticef("%s removed credential %q", self.OperatorName(ctx), credential.ID)
	return nil
}

func applyCredentialParameters(credential *models.Credential, parameters *CredentialParameters) {
	if parameters.Comment != nil {
		credential.Comment = *parameters.Comment
	}
	if parameters.Alias != nil {
		credential.Alias = strings.TrimSpace(*parameters.Alias)
	}
	if parameters.Disabled != nil {
		credential.Disabled = *parameters.Disabled
	}
}

// credentialKeyLength is fixed by the wire format: the SMTP password is the
// key followed by a 16 character signature over it.
const credentialKeyLength = 16

func generateCredentialKey() string {
	buffer := make([]byte, 10)
	if _, err := rand.Read(buffer); err != nil {
		// crypto/rand does not fail on any platform this runs on. Continuing
		// with a weak credential would be worse than stopping.
		panic("api: cannot generate a credential key: " + errorprefix.ForPerson(err))
	}
	return strings.ToLower(base32.StdEncoding.EncodeToString(buffer))[:credentialKeyLength]
}
