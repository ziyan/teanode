package graphtest

import (
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/models"
)

// SeedFinance gives a person an agent that is on, a checking account with two
// transactions and a credit card, and says the two accounts' identifiers.
func SeedFinance(t *testing.T, database db.Database, owner *models.User) (checkingId, cardId string) {
	t.Helper()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent, err := tx.EnsureAgent(owner.ID)
		if err != nil {
			t.Fatalf("EnsureAgent: %s", err)
		}
		if _, err := tx.UpdateAgent(agent.ID, func(found *models.Agent) error { found.Enabled = true; return nil }); err != nil {
			t.Fatal(err)
		}
		source, err := tx.PutAgentSource(&models.AgentKnowledgeSource{
			AgentID: agent.ID, Kind: models.SourceWeb, Name: "institution",
			Specification: models.AgentKnowledgeSpecification{Start: "https://example.test/"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ApplyFinanceSync(agent.ID, source.ID, &finance.SyncResult{
			Accounts: []finance.Account{
				{
					ProviderAccountID: "account-checking", AccountName: "Everyday Checking", AccountMask: "0001", AccountKind: finance.AccountKindDepository,
					CurrencyCode: "USD", CurrentBalance: "1200.50", AvailableBalance: "1100.50", ProviderMetadata: []byte(`{"secretField":"provider-only-text"}`),
				},
				{
					ProviderAccountID: "account-card", AccountName: "Travel Card", AccountKind: finance.AccountKindCredit, CurrencyCode: "USD",
					CurrentBalance: "-340.25", AvailableBalance: "659.75",
				},
			},
			Added: []finance.Transaction{
				{
					ProviderTransactionID: "t1", ProviderAccountID: "account-checking", PostedOn: "2026-09-10", Amount: "-42.17", CurrencyCode: "USD",
					Description: "CORNER GROCER 0412 private memo", MerchantName: "Corner Grocer",
				},
				{
					ProviderTransactionID: "t2", ProviderAccountID: "account-checking", PostedOn: "2026-09-01", Amount: "2500", CurrencyCode: "USD",
					Description: "PAYROLL EXAMPLE CO",
				},
			},
		}, "2026-09-15"); err != nil {
			t.Fatal(err)
		}
		accounts, err := tx.ListFinanceAccounts(agent.ID, "")
		if err != nil || len(accounts) != 2 {
			t.Fatalf("ListFinanceAccounts: %+v %v", accounts, err)
		}
		for _, account := range accounts {
			if account.AccountName == "Everyday Checking" {
				checkingId = account.ID
			} else {
				cardId = account.ID
			}
		}
	})
	return checkingId, cardId
}

const ShareFinanceQuery = `mutation ($financeAccountId: String!, $granteeUserId: String, $granteeCircleId: String, $financeShareLevel: String!) {
  ShareFinanceAccount(financeAccountId: $financeAccountId, granteeUserId: $granteeUserId, granteeCircleId: $granteeCircleId, financeShareLevel: $financeShareLevel) {
    id financeAccountId accountName accountMask granteeUserId granteeUsername granteeCircleId granteeCircleName financeShareLevel createdAt
  }
}`
