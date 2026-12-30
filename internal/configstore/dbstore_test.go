package configstore_test

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/configstore"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestStoredInvalidConfigurationKeepsOldVisibleErrorText(test *testing.T) {
	database, releaseDatabase := dbtest.AcquireDatabase(test)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		test.Fatal(err)
	}
	seed := config.Example()
	seed.Server.DataDirectory = test.TempDir()
	originalName := seed.Server.Name
	seed.Server.Name = "bad host"
	rows, err := config.ToRows(seed, 0, nil)
	if err != nil {
		test.Fatal(err)
	}
	version, err := database.SaveConfiguration(rows)
	if err != nil {
		test.Fatal(err)
	}
	_, err = configstore.OpenStore(database, seed.Database, nil)
	if err == nil {
		test.Fatal("an invalid stored configuration was opened")
	}
	want := "config: the stored configuration is not usable: server.name: \"bad host\" is not a host name"
	if got := errorprefix.ForPerson(err); got != want {
		test.Fatalf("visible error text = %q, want %q", got, want)
	}
	seed.Server.Name = originalName
	seed.Server.DataDirectory = "relative"
	rows, err = config.ToRows(seed, version, nil)
	if err != nil {
		test.Fatal(err)
	}
	if _, err := database.SaveConfiguration(rows); err != nil {
		test.Fatal(err)
	}
	_, err = configstore.OpenStore(database, seed.Database, nil)
	if err == nil {
		test.Fatal("a relative data directory was accepted")
	}
	want = "config: server.dataDirectory is \"relative\", which is relative; it has to be an absolute path now that there is no configuration file to resolve it against"
	if got := errorprefix.ForPerson(err); got != want {
		test.Fatalf("visible error text = %q, want %q", got, want)
	}
}

func TestUpdateRetriesAgainstAConcurrentReplacement(test *testing.T) {
	database, releaseDatabase := dbtest.AcquireDatabase(test)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		test.Fatal(err)
	}
	seed := config.Example()
	seed.Server.DataDirectory = test.TempDir()
	seed.Server.Secret = strings.Repeat("s", 40)
	seed.Server.LogLevel = "INFO"
	if _, err := configstore.Initialize(database, func() (*config.Configuration, error) { return seed, nil }, nil); err != nil {
		test.Fatal(err)
	}
	store, err := configstore.OpenStore(database, seed.Database, nil)
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	attemptCount := 0
	err = store.Update(func(changed *config.Configuration) error {
		attemptCount++
		changed.Server.Name = "updated.example.org"
		if attemptCount == 1 {
			// A second writer commits after Update took its snapshot.
			seed.Server.LogLevel = "DEBUG"
			_, err := configstore.Replace(database, seed, nil)
			return err
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	if attemptCount != 2 {
		test.Fatalf("got %d attempts, want 2", attemptCount)
	}
	saved, err := configstore.LoadStored(database, nil)
	if err != nil {
		test.Fatal(err)
	}
	for _, configuration := range []*config.Configuration{store.Current(), saved} {
		if configuration.Server.Name != "updated.example.org" || configuration.Server.LogLevel != "DEBUG" {
			test.Fatalf("lost an edit: server name %q, log level %q", configuration.Server.Name, configuration.Server.LogLevel)
		}
	}
}
