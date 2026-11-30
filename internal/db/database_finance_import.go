package db

import (
	"fmt"
)

// FinanceImportRecords is what one import job created: the receipts and
// tax forms, to open them, how many transactions, and the finance accounts
// those are on. Rows from before the job was remembered are in none.
type FinanceImportRecords struct {
	FinanceReceiptIDs       []string
	FinanceTaxFormIDs       []string
	TaxYear                 int // of the first tax form, zero when there is none
	FinanceTransactionCount int
	FinanceAccountIDs       []string
}

// FinanceImportOperation is what the list of finance imports reads of the
// rows its jobs created.
type FinanceImportOperation interface {
	// SetFinanceTransactionsAgentJob records the import job that inserted
	// the finance transactions, which the caller has just inserted.
	SetFinanceTransactionsAgentJob(agentId string, financeTransactionIds []string, agentJobId string) error

	// ListFinanceImportRecords is what each of the jobs created, by job id;
	// a job that created nothing is not in the map.
	ListFinanceImportRecords(agentId string, agentJobIds []string) (map[string]*FinanceImportRecords, error)
}

func (self *transaction) SetFinanceTransactionsAgentJob(agentId string, financeTransactionIds []string, agentJobId string) error {
	if agentId == "" || agentJobId == "" {
		return fmt.Errorf("%w: finance transactions are made by a job of an agent", ErrInvalidArguments)
	}
	if len(financeTransactionIds) == 0 {
		return nil
	}
	return self.tx.Exec(`UPDATE "agent_finance_transaction" SET "agent_job_id" = ? WHERE "agent_id" = ? AND "id" IN ?`,
		agentJobId, agentId, financeTransactionIds).Error
}

func (self *transaction) ListFinanceImportRecords(agentId string, agentJobIds []string) (map[string]*FinanceImportRecords, error) {
	records := map[string]*FinanceImportRecords{}
	if len(agentJobIds) == 0 {
		return records, nil
	}
	recordsOf := func(agentJobId string) *FinanceImportRecords {
		if records[agentJobId] == nil {
			records[agentJobId] = &FinanceImportRecords{FinanceReceiptIDs: []string{}, FinanceTaxFormIDs: []string{}, FinanceAccountIDs: []string{}}
		}
		return records[agentJobId]
	}
	type idRow struct {
		AgentJobID string `gorm:"column:agent_job_id"`
		ID         string `gorm:"column:id"`
		TaxYear    int    `gorm:"column:tax_year"`
	}
	var receiptRows, taxFormRows []idRow
	if err := self.tx.Raw(`SELECT "agent_job_id", "id", 0 AS "tax_year" FROM "agent_finance_receipt" WHERE "agent_id" = ? AND "agent_job_id" IN ?
		ORDER BY "created_at", "id"`, agentId, agentJobIds).Scan(&receiptRows).Error; err != nil {
		return nil, err
	}
	for _, row := range receiptRows {
		found := recordsOf(row.AgentJobID)
		found.FinanceReceiptIDs = append(found.FinanceReceiptIDs, row.ID)
	}
	if err := self.tx.Raw(`SELECT "agent_job_id", "id", "tax_year" FROM "agent_finance_tax_form" WHERE "agent_id" = ? AND "agent_job_id" IN ?
		ORDER BY "created_at", "id"`, agentId, agentJobIds).Scan(&taxFormRows).Error; err != nil {
		return nil, err
	}
	for _, row := range taxFormRows {
		found := recordsOf(row.AgentJobID)
		if len(found.FinanceTaxFormIDs) == 0 {
			found.TaxYear = row.TaxYear
		}
		found.FinanceTaxFormIDs = append(found.FinanceTaxFormIDs, row.ID)
	}
	var transactionRows []struct {
		AgentJobID       string `gorm:"column:agent_job_id"`
		FinanceAccountID string `gorm:"column:finance_account_id"`
		TransactionCount int    `gorm:"column:transaction_count"`
	}
	if err := self.tx.Raw(`SELECT "agent_job_id", "finance_account_id", count(*) AS "transaction_count" FROM "agent_finance_transaction"
		WHERE "agent_id" = ? AND "agent_job_id" IN ? GROUP BY "agent_job_id", "finance_account_id" ORDER BY "agent_job_id", "finance_account_id"`,
		agentId, agentJobIds).Scan(&transactionRows).Error; err != nil {
		return nil, err
	}
	for _, row := range transactionRows {
		found := recordsOf(row.AgentJobID)
		found.FinanceTransactionCount += row.TransactionCount
		found.FinanceAccountIDs = append(found.FinanceAccountIDs, row.FinanceAccountID)
	}
	return records, nil
}
