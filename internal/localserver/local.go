// Package localserver reads the server's database for the client console.
// It keeps local sign-in, DKIM output before server startup, and hook installation
// working without giving client commands a general database opener.
package localserver

import (
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/configstore"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// LoadConfiguration reads the stored configuration for a command that
// only looks at it.
func LoadConfiguration() (*config.Configuration, error) {
	return configstore.LoadLocalConfiguration()
}

// LoadDomains reads every domain from the database the environment
// names, for a command that runs where the server does but without it.
func LoadDomains() ([]*models.Domain, error) {
	store, closeDatabase, err := configstore.OpenLocalStore()
	if err != nil {
		return nil, err
	}
	defer closeDatabase()
	defer func() {
		_ = store.Close()
	}()
	database, closeAgain, err := configstore.OpenLocalDatabase()
	if err != nil {
		return nil, err
	}
	defer closeAgain()
	if err := database.SetSecret(store.Current().Secret()); err != nil {
		return nil, err
	}
	var domains []*models.Domain
	err = database.Transaction(func(transaction db.Transaction) error {
		var err error
		domains, err = transaction.ListDomains()
		return err
	})
	return domains, err
}
