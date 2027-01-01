package graphaccess

import (
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/ziyan/teanode/internal/models"
)

// WebAuthnUser adapts an account and its credentials to what the library wants.
type WebAuthnUser struct {
	User     *models.User
	Passkeys []*models.Passkey
}

// WebAuthnID is the stable handle an authenticator stores beside the
// credential. The account's identifier, which never changes — a username
// would, and every passkey would stop resolving when it did.
func (self *WebAuthnUser) WebAuthnID() []byte { return []byte(self.User.ID) }

func (self *WebAuthnUser) WebAuthnName() string { return self.User.Username }

func (self *WebAuthnUser) WebAuthnDisplayName() string {
	if self.User.Name != "" {
		return self.User.Name
	}
	return self.User.Username
}

func (self *WebAuthnUser) WebAuthnCredentials() []webauthn.Credential {
	credentials := make([]webauthn.Credential, 0, len(self.Passkeys))
	for _, passkey := range self.Passkeys {
		credentials = append(credentials, webauthn.Credential{
			ID:              passkey.CredentialID,
			PublicKey:       passkey.PublicKey,
			AttestationType: passkey.AttestationType,
			Transport:       ProtocolTransports(passkey.Transports),
			Flags: webauthn.CredentialFlags{
				BackupEligible: passkey.BackupEligible,
				BackupState:    passkey.BackupState,
			},
			Authenticator: webauthn.Authenticator{
				AAGUID: passkey.AAGUID,
				// The counter is whatever the authenticator reported
				SignCount:    uint32(passkey.SignCount),
				CloneWarning: false,
			},
		})
	}
	return credentials
}

func ProtocolTransports(transports []string) []protocol.AuthenticatorTransport {
	converted := make([]protocol.AuthenticatorTransport, 0, len(transports))
	for _, transport := range transports {
		converted = append(converted, protocol.AuthenticatorTransport(transport))
	}
	return converted
}
