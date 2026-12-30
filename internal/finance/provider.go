// Package finance talks to the providers that sign in to a person's
// financial institutions, and to the European Central Bank for exchange
// rates. It talks to nothing else: it holds no database handle and reads
// no settings, so everything in it can be tested against an httptest
// server alone, and the agent's reader decides what to keep.
//
// Two conventions hold for everything this package returns. An amount is
// a decimal string, never a float, with negative meaning money leaving the
// account whichever way the provider signs it. And every account and
// transaction carries the provider's whole object as it arrived, because
// a provider sends more than the normalized fields hold and SimpleFIN
// keeps only about ninety days: what is not kept at sync time is gone.
package finance

import (
	"context"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/version"
)

var log = logging.MustGetLogger("finance")

// IsOwedBalancePositive says whether the accounts of a finance source of
// this provider report what is owed as a positive balance, as each
// provider's Account says when it syncs: Plaid does; SimpleFIN and an
// imported statement, whose institutions write the holder's side, do not.
// It is for reading a stored balance, which keeps the provider's sign.
func IsOwedBalancePositive(providerKind ProviderKind) bool {
	return providerKind == ProviderKindPlaid
}

// CredentialDescription is what a provider says about a credential a
// person brings from elsewhere, asked before a finance source is made for
// it: the answer proves the credential works, and says what to call it.
type CredentialDescription struct {
	// ProviderReference is Plaid's id for the link; empty for SimpleFIN.
	ProviderReference string
	InstitutionID     string
	InstitutionName   string
}

// Provider is what the agent's reader needs of a provider once a finance
// source exists. Linking differs too much between the two to share an
// interface: Plaid's goes through a browser widget and a token exchange,
// SimpleFIN's through a token the person pastes.
type Provider interface {
	Kind() ProviderKind
	Sync(ctx context.Context, credential string, cursor string) (*SyncResult, error)
	Remove(ctx context.Context, credential string) error
}

// ErrSignInRequired is the institution refusing the stored sign-in until
// the person signs in again. Retrying does not help, so the reader stops
// calling the provider until the finance source is repaired.
var ErrSignInRequired = errorprefix.New("finance: the institution needs the person to sign in again")

// ErrCredentialRefused is a provider refusing the credential itself: for
// SimpleFIN, the person revoked access on the bridge's website or the
// bridge ended it; for Plaid, the link is gone or the person withdrew
// their consent. Unlike a sign-in, it cannot be repaired: the person
// deletes the finance source and links the institution again, and until
// then the reader does not call the provider.
var ErrCredentialRefused = errorprefix.New("finance: the provider refused the credential; access may have been revoked")

// UserAgent is what every request this package makes says it is. The
// SimpleFIN bridge refuses a request with a generic library's user agent,
// the one-time claim included, and naming the version lets a provider tell
// an old build from a new one when something goes wrong.
func UserAgent() string {
	return "teanode/" + version.Version()
}
