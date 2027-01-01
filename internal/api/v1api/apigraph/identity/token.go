package identity

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/models"
)

type TokenQuery interface {
	// List this account's API tokens. The tokens themselves are not stored
	// and cannot be listed; only what they were issued for, and when each was
	// last used. The tokens apps hold are listed by app, with ListApps.
	ListTokens(ctx context.Context, arguments ListTokensArguments) ([]*Token, error)
}

type TokenMutation interface {
	// Create an API token and return it. It is shown only in this reply,
	// because only a hash of it is kept.
	CreateToken(ctx context.Context, arguments CreateTokenArguments) (*CreatedToken, error)

	// Rename an API token, or give it a new lifetime counted from now. The
	// token itself stays the same, so whatever holds it keeps working.
	UpdateToken(ctx context.Context, arguments UpdateTokenArguments) (*Token, error)

	// Revoke an API token. The row is kept for a while, marked revoked, so
	// the list can say so rather than the token quietly disappearing.
	DeleteToken(ctx context.Context, arguments DeleteTokenArguments) error
}

// Token is an issued API token, without the secret.
type Token struct {
	// ID of the Token, which is also the first half of the token string
	ID string `json:"id"`

	// What holds it, for example "laptop"
	Name string `json:"name"`

	// The account it belongs to, and acts as
	Username string `json:"username"`

	// When it was issued
	Created time.Time `json:"created"`

	// When it stops working, or null if it does not expire
	Expires *time.Time `json:"expires,omitempty"`

	// When it was last used, or null if it never has been. Recorded at most
	// once a minute, so it is accurate to about that.
	LastUsed *time.Time `json:"lastUsed,omitempty"`

	// Where it was last used from
	LastUsedIP string `json:"lastUsedIp,omitempty"`

	// When it was revoked, or null while it still works
	Revoked *time.Time `json:"revoked,omitempty"`
}

// CreatedToken is a newly issued Token together with the secret, which is not
// recoverable afterwards.
type CreatedToken struct {
	Token *Token `json:"token"`

	// The token to pass as "Authorization: Bearer". Shown only once.
	Secret string `json:"secret"`
}

func describeToken(token *models.Token) *Token {
	if token == nil {
		return nil
	}
	return &Token{
		ID:         token.ID,
		Name:       token.Name,
		Username:   token.Username,
		Created:    token.CreatedAt,
		Expires:    optionalTime(token.ExpiresAt),
		LastUsed:   optionalTime(token.UsedAt),
		LastUsedIP: token.IP,
		Revoked:    optionalTime(token.RevokedAt),
	}
}

// optionalTime turns the zero time into a null, so that "never" reads as an
// absent field rather than as the first of January in the year one.
func optionalTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

type ListTokensArguments struct {
	// Include tokens that have been revoked, which the list shows so that a
	// revocation is visible rather than the row disappearing.
	IncludeRevoked *bool `json:"includeRevoked" graphapi:"nullable"`

	// Whose tokens. Only the console may name somebody else; see owner.
	Username *string `json:"username" graphapi:"nullable"`
}

func (self *IdentityResolver) ListTokens(ctx context.Context, arguments ListTokensArguments) ([]*Token, error) {
	if _, err := self.requireSignedIn(ctx); err != nil {
		return nil, err
	}

	username, err := self.owner(ctx, arguments.Username)
	if err != nil {
		return nil, err
	}

	stored, err := self.Authenticator.ListTokens(username, arguments.IncludeRevoked != nil && *arguments.IncludeRevoked)
	if err != nil {
		return nil, err
	}

	tokens := make([]*Token, 0, len(stored))
	for _, token := range stored {
		// An app's token is replaced at every renewal, so it is listed by
		// app instead, where it can be named and disconnected.
		if token.ClientID != "" {
			continue
		}
		tokens = append(tokens, describeToken(token))
	}
	return tokens, nil
}

type CreateTokenArguments struct {
	// What holds it, for example "laptop"
	Name string `json:"name"`

	// Which account it belongs to and acts as. Only the console may name
	// somebody else; see owner.
	Username *string `json:"username" graphapi:"nullable"`

	// How long it lasts, for example "30d" or "720h". Omit for a token
	// that does not expire.
	Lifetime *string `json:"lifetime" graphapi:"nullable"`
}

// parseLifetime reads how long a token lasts: a length of time in days or
// in anything Go reads as one, and never nothing or less.
func parseLifetime(value string) (time.Duration, error) {
	parsed, err := config.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not a length of time, for example 30d or 720h", api.ErrInvalidArguments, value)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%w: a lifetime has to be in the future", api.ErrInvalidArguments)
	}
	return time.Duration(parsed), nil
}

func (self *IdentityResolver) CreateToken(ctx context.Context, arguments CreateTokenArguments) (*CreatedToken, error) {
	if _, err := self.requireSignedIn(ctx); err != nil {
		return nil, err
	}
	if err := RefuseImpersonation(ctx, "a token"); err != nil {
		return nil, err
	}

	username, err := self.owner(ctx, arguments.Username)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(arguments.Name)
	if name == "" {
		return nil, fmt.Errorf("apigraph: a name is required, so that a token can be recognized later")
	}

	var lifetime time.Duration
	if arguments.Lifetime != nil && strings.TrimSpace(*arguments.Lifetime) != "" {
		if lifetime, err = parseLifetime(*arguments.Lifetime); err != nil {
			return nil, err
		}
	}

	token, secret, err := self.Authenticator.IssueToken(username, name, lifetime)
	if err != nil {
		return nil, err
	}
	return &CreatedToken{Token: describeToken(token), Secret: secret}, nil
}

type UpdateTokenArguments struct {
	// ID of the Token to change
	TokenID string `json:"tokenId"`

	// Whose token. Only the console may name somebody else; see owner.
	Username *string `json:"username" graphapi:"nullable"`

	// A new name. Omit to keep the one it has.
	Name *string `json:"name" graphapi:"nullable"`

	// A new lifetime counted from now, for example "30d" or "720h", or
	// "never" for a token that does not expire. Omit to keep the expiry it
	// has.
	Lifetime *string `json:"lifetime" graphapi:"nullable"`
}

// tokenLifetimeNever is the lifetime of a token that does not expire.
const tokenLifetimeNever = "never"

func (self *IdentityResolver) UpdateToken(ctx context.Context, arguments UpdateTokenArguments) (*Token, error) {
	if _, err := self.requireSignedIn(ctx); err != nil {
		return nil, err
	}

	username, err := self.owner(ctx, arguments.Username)
	if err != nil {
		return nil, err
	}
	if arguments.Name == nil && arguments.Lifetime == nil {
		return nil, fmt.Errorf("%w: say a new name, a new lifetime, or both", api.ErrInvalidArguments)
	}
	var lifetime *time.Duration
	if arguments.Lifetime != nil {
		// A longer life is a new lasting credential in all but name.
		if err := RefuseImpersonation(ctx, "a token's lifetime"); err != nil {
			return nil, err
		}
		var parsed time.Duration
		if strings.TrimSpace(*arguments.Lifetime) != tokenLifetimeNever {
			if parsed, err = parseLifetime(*arguments.Lifetime); err != nil {
				return nil, err
			}
		}
		lifetime = &parsed
	}
	token, err := self.Authenticator.UpdateToken(username, arguments.TokenID, arguments.Name, lifetime)
	if err != nil {
		return nil, err
	}
	return describeToken(token), nil
}

type DeleteTokenArguments struct {
	// ID of the Token to revoke
	TokenID string `json:"tokenId"`

	// Whose token. Only the console may name somebody else; see owner. Without
	// it the console could issue tokens and list them but never revoke one,
	// which is where somebody who has lost theirs is standing.
	Username *string `json:"username" graphapi:"nullable"`
}

func (self *IdentityResolver) DeleteToken(ctx context.Context, arguments DeleteTokenArguments) error {
	if _, err := self.requireSignedIn(ctx); err != nil {
		return err
	}

	username, err := self.owner(ctx, arguments.Username)
	if err != nil {
		return err
	}
	if err := self.Authenticator.RevokeToken(username, arguments.TokenID); err != nil {
		return err
	}
	log.Noticef("%s revoked API token %s", username, arguments.TokenID)
	return nil
}

// owner resolves whose credentials an operation is about.
//
// An account may only ever act on its own: a token acts as the person it
// belongs to, so listing or issuing somebody else's is handing over a way to
// become them, and the dashboard has no reason to offer it.
//
// The console is the exception, and has to be. It authenticates with a token
// minted from the server secret and is not an account at all, so it has no
// tokens of its own — "teanode token create --user ziyan" run on the server is
// how a new operator gets their first one. Whoever can do that can already
// read the configuration, so it grants nothing they did not have.
func (self *IdentityResolver) owner(ctx context.Context, requested *string) (string, error) {
	authenticated := api.ContextAuthenticatedUsername(ctx)

	if authenticated == config.LocalUsername {
		if requested == nil || strings.TrimSpace(*requested) == "" {
			return "", fmt.Errorf("apigraph: the console is not an account, so say whose this is with --user")
		}
		named := strings.TrimSpace(*requested)
		if user, err := self.Database.GetUserByUsername(named); err != nil {
			return "", err
		} else if user == nil {
			return "", fmt.Errorf("apigraph: there is no account called %q", named)
		}
		return named, nil
	}

	if requested != nil && strings.TrimSpace(*requested) != "" && strings.TrimSpace(*requested) != authenticated {
		return "", fmt.Errorf("apigraph: an account can only manage its own credentials")
	}
	return authenticated, nil
}
