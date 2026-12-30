package cmd

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/configstore"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func localServerDatabase(test *testing.T) db.Database {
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
	localServerDatabase(test)
	connection, err := openTarget(&target{Local: true})
	if err != nil {
		test.Fatal(err)
	}
	if connection.URL() != "http://127.0.0.1:19081" || connection.Token() == "" {
		test.Fatalf("local API connection = %q, token present = %t", connection.URL(), connection.Token() != "")
	}
}

func TestDkimShowReadsDomainsBeforeServerStarts(test *testing.T) {
	database := localServerDatabase(test)
	if err := database.SetSecret([]byte(strings.Repeat("s", 40))); err != nil {
		test.Fatal(err)
	}
	key, err := models.GenerateDomainKey("example1")
	if err != nil {
		test.Fatal(err)
	}
	if err := database.Transaction(func(transaction db.Transaction) error {
		_, err := transaction.CreateDomain(&models.Domain{Domain: "garden.example", DKIM: key})
		return err
	}); err != nil {
		test.Fatal(err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		test.Fatal(err)
	}
	originalOutput := os.Stdout
	os.Stdout = writer
	test.Cleanup(func() { os.Stdout = originalOutput })
	err = NewDKIMCommand().Run(test.Context(), []string{"dkim", "show", "garden.example"})
	os.Stdout = originalOutput
	_ = writer.Close()
	output, readError := io.ReadAll(reader)
	_ = reader.Close()
	if readError != nil {
		test.Fatal(readError)
	}
	if err != nil {
		test.Fatal(err)
	}
	if !bytes.Contains(output, []byte("example1._domainkey.garden.example")) {
		test.Fatalf("offline DKIM record was not printed: %q", output)
	}
}

func TestHookInstallFindsTheLocalServer(test *testing.T) {
	localServerDatabase(test)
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
