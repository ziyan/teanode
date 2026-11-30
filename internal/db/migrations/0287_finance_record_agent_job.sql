-- A receipt, a tax form or a transaction remembers the import job that
-- created it, so the list of imports can say what each one made and open it.
-- Rows from before this stay NULL. It is not a foreign key: the runs the
-- tests make carry a job that was never stored, and a name left behind by a
-- job that was cleared away is read by nothing.
ALTER TABLE "agent_finance_receipt"
    ADD COLUMN "agent_job_id" character varying(32);
ALTER TABLE "agent_finance_tax_form"
    ADD COLUMN "agent_job_id" character varying(32);
ALTER TABLE "agent_finance_transaction"
    ADD COLUMN "agent_job_id" character varying(32);
CREATE INDEX "agent_finance_receipt_agent_job" ON "agent_finance_receipt" ("agent_job_id") WHERE "agent_job_id" IS NOT NULL;
CREATE INDEX "agent_finance_tax_form_agent_job" ON "agent_finance_tax_form" ("agent_job_id") WHERE "agent_job_id" IS NOT NULL;
CREATE INDEX "agent_finance_transaction_agent_job" ON "agent_finance_transaction" ("agent_job_id") WHERE "agent_job_id" IS NOT NULL;
