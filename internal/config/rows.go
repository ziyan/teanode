package config

import (
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/ziyan/teanode/internal/models"
)

// Each configuration section occupies one YAML row.
//
// Both directions of the mapping are here, next to each other, because the
// only thing that can go wrong is the two disagreeing — a section written by
// one and not read by the other is a setting that silently resets.

// settingSections are the parts of the configuration, each one row.
const (
	settingServices  = "services"
	settingServer    = "server"
	settingGraphQl   = "graphql"
	settingListen    = "listen"
	settingImap      = "imap"
	settingTls       = "tls"
	settingSmtp      = "smtp"
	settingDkim      = "dkim"
	settingSession   = "session"
	settingDns       = "dns"
	settingAntivirus = "antivirus"
	settingAntispam  = "antispam"
	settingGeoIp     = "geoip"
	settingPlaces    = "places"
	settingStorage   = "storage"
	settingPhotos    = "photos"
	settingCalls     = "calls"
	settingPasskey   = "passkey"
	settingSso       = "sso"
	settingUpgrade   = "upgrade"
	settingAgent     = "agent"
)

func (self *Configuration) sections() map[string]any {
	return map[string]any{
		settingServices:  &self.Services,
		settingServer:    &self.Server,
		settingGraphQl:   &self.GraphQL,
		settingListen:    &self.Listen,
		settingImap:      &self.IMAP,
		settingTls:       &self.TLS,
		settingSmtp:      &self.SMTP,
		settingDkim:      &self.DKIM,
		settingSession:   &self.Session,
		settingDns:       &self.DNS,
		settingAntivirus: &self.Antivirus,
		settingAntispam:  &self.Antispam,
		settingGeoIp:     &self.GeoIP,
		settingPlaces:    &self.Places,
		settingStorage:   &self.Storage,
		settingPhotos:    &self.Photos,
		settingCalls:     &self.Calls,
		settingPasskey:   &self.Passkey,
		settingSso:       &self.SSO,
		settingUpgrade:   &self.Upgrade,
		settingAgent:     &self.Agent,
	}
}

// FromRows builds a configuration from what the database holds, with the
// server secret from the file when one was named.
//
// Defaults first, then the stored values on top, so a setting added in a new
// release has its default on a database written by an older one rather than
// its zero value — which for a timeout or a port is not a default, it is a
// server that does not work.
func FromRows(rows *models.ConfigurationRows, secretFile *SecretFile) (*Configuration, error) {
	configuration, err := decodeRows(rows)
	if err != nil {
		return nil, err
	}
	if err := applySecretFile(configuration, secretFile); err != nil {
		return nil, err
	}
	// The secrets were sealed with the server secret, which the server
	// section or the file has just supplied.
	if err := openSecrets(configuration); err != nil {
		return nil, err
	}
	return configuration, nil
}

// decodeRows is the stored sections on the defaults, as written: nothing
// opened, and the server secret only if the database still holds it.
func decodeRows(rows *models.ConfigurationRows) (*Configuration, error) {
	configuration := Default()
	for key, target := range configuration.sections() {
		stored, ok := rows.Settings[key]
		if !ok || len(stored) == 0 {
			continue
		}
		if err := yaml.Unmarshal([]byte(stored), target); err != nil {
			return nil, fmt.Errorf("config: cannot read the %q settings: %w", key, err)
		}
	}
	// Settings an older release stored are converted here too, because the
	// database is where a server's settings live and a file is only ever
	// imported.
	configuration.Agent.migrateProviderModels()
	return configuration, nil
}

// ToRows turns a configuration into rows. With a secret file the server
// secret is left out of them, and only its check is written.
func ToRows(self *Configuration, version int64, secretFile *SecretFile) (*models.ConfigurationRows, error) {
	// Sealed on a copy: the configuration in hand stays readable, and only
	// what is written holds ciphertext.
	sealed, err := clone(self)
	if err != nil {
		return nil, err
	}
	if err := sealSecrets(sealed); err != nil {
		return nil, err
	}
	sealed.Server.SecretCheck = secretCheckOf(sealed.Secret())
	if secretFile != nil {
		sealed.Server.Secret = ""
	}
	rows := &models.ConfigurationRows{Version: version, Settings: map[string]string{}}
	for key, value := range sealed.sections() {
		encoded, err := yaml.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("config: cannot write the %q settings: %w", key, err)
		}
		rows.Settings[key] = string(encoded)
	}
	return rows, nil
}

// PrepareStoredSecret checks the file before opening the store and reports
// whether the database still holds a copy of the secret.
func PrepareStoredSecret(rows *models.ConfigurationRows, secretFile *SecretFile) (bool, error) {
	stored, err := decodeRows(rows)
	if err != nil {
		return false, err
	}
	if err := prepareSecretFile(stored, secretFile); err != nil {
		return false, err
	}
	return IsSecretStored(stored), nil
}
