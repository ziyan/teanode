package db

import (
	"context"
	"os"
	"testing"
)

func TestWithoutJitRestoresTheNextRead(test *testing.T) {
	host := os.Getenv("TEANODE_TEST_DATABASE_HOST")
	if host == "" {
		test.Skip("TEANODE_TEST_DATABASE_HOST is not set")
	}
	database, err := Open(&Settings{Host: host, Port: 5432, User: "teanode", Password: "teanode", DBName: "postgres", BackendID: "fixture"})
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	for _, previous := range []string{"on", "off"} {
		test.Run(previous, func(test *testing.T) {
			err := database.TransactionContext(context.Background(), func(operation Transaction) error {
				transaction := operation.(*transaction)
				var configured string
				if err := transaction.tx.Raw(`SELECT set_config('jit', ?, true)`, previous).Scan(&configured).Error; err != nil {
					return err
				}
				var during string
				if err := transaction.withoutJit(func() error {
					return transaction.tx.Raw(`SELECT current_setting('jit')`).Scan(&during).Error
				}); err != nil {
					return err
				}
				if during != "off" {
					test.Fatalf("search ran with jit=%s", during)
				}
				if err := transaction.tx.Raw(`SELECT current_setting('jit')`).Scan(&configured).Error; err != nil {
					return err
				}
				if configured != previous {
					test.Fatalf("next read has jit=%s, wanted %s", configured, previous)
				}
				return nil
			})
			if err != nil {
				test.Fatal(err)
			}
		})
	}
}
