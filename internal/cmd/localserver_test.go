package cmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/configstore"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

// LocalServerDatabase prepares a local server configuration for command tests.
func LocalServerDatabase(test *testing.T) db.Database {
	test.Helper()
	database, releaseDatabase := dbtest.AcquireDatabase(test)
	test.Cleanup(releaseDatabase)
	seed := config.Example()
	seed.Server.DataDirectory = test.TempDir()
	seed.Server.Secret = strings.Repeat("s", 40)
	seed.Session.Key = strings.Repeat("k", 40)
	seed.Listen.HTTP = "127.0.0.1:19081"
	if _, err := configstore.Initialize(database, func() (*config.Configuration, error) { return seed, nil }, nil); err != nil {
		test.Fatal(err)
	}
	name := dbtest.QueryString(test, database, "SELECT current_database()")
	test.Setenv("TEANODE_DATABASE_URL", fmt.Sprintf("postgres://teanode:teanode@%s:5432/%s?sslmode=disable", os.Getenv("TEANODE_TEST_DATABASE_HOST"), name))
	return database
}

func TestLocalProfileMintsTokenFromStoredConfiguration(test *testing.T) {
	LocalServerDatabase(test)
	connection, err := openTarget(&target{Local: true})
	if err != nil {
		test.Fatal(err)
	}
	if connection.URL() != "http://127.0.0.1:19081" || connection.Token() == "" {
		test.Fatalf("local API connection = %q, token present = %t", connection.URL(), connection.Token() != "")
	}
}

func TestHookInstallFindsTheLocalServer(test *testing.T) {
	LocalServerDatabase(test)
	home := test.TempDir()
	test.Setenv("HOME", home)
	test.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	var output bytes.Buffer
	command := &cli.Command{
		Name: "teanode",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "url"}, &cli.StringFlag{Name: "token"},
			&cli.StringFlag{Name: "profile"}, &cli.BoolFlag{Name: "insecure"},
			&cli.BoolFlag{Name: "read-only"},
		},
		Commands: []*cli.Command{NewHookCommand()},
		Writer:   &output,
	}
	if err := command.Run(context.Background(), []string{"teanode", "hook", "install", "codex"}); err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(output.String(), "--profile local hook codex") {
		test.Fatalf("local profile was not installed: %q", output.String())
	}
}
