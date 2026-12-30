package budget

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/models"
)

type financeFixture struct {
	database db.Database
	agent    *models.Agent
	source   *models.AgentKnowledgeSource
}

func newFinanceFixture(t *testing.T) *financeFixture {
	t.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	t.Cleanup(closeDatabase)
	fixture := &financeFixture{database: database}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		owner, err := tx.CreateUser(&models.User{Username: "budget-reader", Timezone: "UTC"})
		if err != nil {
			t.Fatal(err)
		}
		if fixture.agent, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, IsAlertsEnabled: true}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		settingsJson, _ := json.Marshal(models.FinanceSourceSettings{InstitutionName: "Example Credit Union"})
		if fixture.source, err = tx.PutAgentSource(&models.AgentKnowledgeSource{
			AgentID: fixture.agent.ID, Kind: models.SourceFinance, Name: "example-credit-union", Enabled: true, Cron: models.FinanceSourceCron,
			Specification: models.AgentKnowledgeSpecification{Type: string(finance.ProviderKindSimpleFIN), Settings: settingsJson},
		}); err != nil {
			t.Fatalf("PutAgentSource: %s", err)
		}

	})
	return fixture
}

func (self *financeFixture) spendingCategoryIdNamed(t *testing.T, agentId, name string) string {
	t.Helper()
	identifier := ""
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		if _, err := tx.EnsureDefaultSpendingCategories(agentId); err != nil {
			t.Fatalf("EnsureDefaultSpendingCategories: %s", err)
		}
		spendingCategories, err := tx.ListSpendingCategories(agentId)
		if err != nil {
			t.Fatalf("ListSpendingCategories: %s", err)
		}
		for _, spendingCategory := range spendingCategories {
			if spendingCategory.SpendingCategoryName == name {
				identifier = spendingCategory.ID
			}
		}
	})
	if identifier == "" {
		t.Fatalf("no spending category %q", name)
	}
	return identifier
}

func (self *financeFixture) applySync(t *testing.T, result *finance.SyncResult) {
	t.Helper()
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		if _, err := tx.ApplyFinanceSync(self.agent.ID, self.source.ID, result, time.Now().UTC().Format(time.DateOnly)); err != nil {
			t.Fatalf("ApplyFinanceSync: %s", err)
		}
	})
}

func inventedAccount() finance.Account {
	return finance.Account{
		ProviderAccountID: "account-1", AccountName: "Everyday Checking", AccountKind: finance.AccountKindDepository,
		CurrencyCode: "USD", CurrentBalance: "1200.0000", BalanceAt: time.Now(), ProviderMetadata: json.RawMessage(`{}`),
	}
}

func inventedTransaction(identifier, postedOn, amount, description, merchantName, providerCategoryDetailed string) finance.Transaction {
	return finance.Transaction{
		ProviderTransactionID: identifier, ProviderAccountID: "account-1", PostedOn: postedOn, Amount: amount, CurrencyCode: "USD",
		Description: description, MerchantName: merchantName, ProviderCategoryDetailed: providerCategoryDetailed,
		ProviderMetadata: json.RawMessage(`{}`),
	}
}
