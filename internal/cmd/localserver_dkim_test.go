package cmd_test

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/cmd/dkim"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func TestDKIMShowReadsDomainsBeforeServerStarts(test *testing.T) {
	database := cmd.LocalServerDatabase(test)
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
	err = dkim.NewCommand().Run(test.Context(), []string{"dkim", "show", "garden.example"})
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
