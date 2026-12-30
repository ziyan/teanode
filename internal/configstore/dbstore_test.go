package configstore_test

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/configstore"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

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
