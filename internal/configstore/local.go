package configstore

import (
	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/bootstrap"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

var localCommandLog = logging.MustGetLogger("cmd")

// OpenLocalStore opens the configuration where the server keeps it: the
// database named by the environment.
//
// This is what "on the server itself, nothing has to be set up first" means
// now. The command reads the same variables the server reads, so running it
// in the same container, or with the same env file, reaches the same
// configuration. From anywhere else, use --url and a token.
//
// The caller closes the returned store and then calls the returned function,
// which closes the database under it.
func OpenLocalStore() (config.Store, func(), error) {
	bootstrapped, err := bootstrap.Load()
	if err != nil {
		return nil, nil, err
	}

	database, closeDatabase, err := OpenBootstrapDatabase(bootstrapped)
	if err != nil {
		return nil, nil, err
	}

	secretFile, err := bootstrapped.ReadSecretFile()
	if err != nil {
		closeDatabase()
		return nil, nil, err
	}

	// Deliberately not migrating. A command line tool that silently changes
	// the schema of a database a server is running against is a way to be
	// surprised; "teanode-server run" and "teanode-server config init" do it, at a moment
	// when the operator is expecting a deployment.
	store, err := OpenStore(database, bootstrapped.Database, secretFile)
	if err != nil {
		closeDatabase()
		return nil, nil, errorprefix.Errorf("configstore: cannot read the configuration from the database: %w", err)
	}
	return store, closeDatabase, nil
}

// OpenLocalDatabase connects to the database the environment names, for the
// commands that read and write tables rather than the configuration.
//
// Deliberately not migrating, for the same reason OpenLocalStore does not: a
// command line tool that silently changes the schema of a database a server
// is running against is a way to be surprised.
func OpenLocalDatabase() (db.Database, func(), error) {
	bootstrapped, err := bootstrap.Load()
	if err != nil {
		return nil, nil, err
	}
	return OpenBootstrapDatabase(bootstrapped)
}

// OpenBootstrapDatabase connects to the database the environment names,
// without migrating it. The caller calls the returned function to close it.
func OpenBootstrapDatabase(bootstrapped *bootstrap.Bootstrap) (db.Database, func(), error) {
	database, err := db.Open(&db.Settings{
		Host:     bootstrapped.Database.Host,
		Port:     bootstrapped.Database.Port,
		User:     bootstrapped.Database.User,
		Password: bootstrapped.Database.Password,
		DBName:   bootstrapped.Database.Name,
		SSLMode:  bootstrapped.Database.SSLMode,

		SSLRootCertificate: bootstrapped.Database.SSLRootCertificate,
		LogQueries:         bootstrapped.Database.LogQueries,
		BackendID:          bootstrapped.InstanceID,
	})
	if err != nil {
		return nil, nil, errorprefix.Errorf("configstore: cannot connect to the database at %s:%d: %w",
			bootstrapped.Database.Host, bootstrapped.Database.Port, err)
	}
	return database, func() {
		if err := database.Close(); err != nil {
			localCommandLog.Errorf("failed to close database: %s", err)
		}
	}, nil
}

// LoadLocalConfiguration reads the stored configuration for a command that
// only looks at it.
func LoadLocalConfiguration() (*config.Configuration, error) {
	store, closeDatabase, err := OpenLocalStore()
	if err != nil {
		return nil, err
	}
	defer closeDatabase()
	defer func() {
		_ = store.Close()
	}()
	return store.Current(), nil
}
