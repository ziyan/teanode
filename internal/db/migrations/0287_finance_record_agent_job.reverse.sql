DROP INDEX IF EXISTS "agent_finance_transaction_agent_job";
DROP INDEX IF EXISTS "agent_finance_tax_form_agent_job";
DROP INDEX IF EXISTS "agent_finance_receipt_agent_job";
ALTER TABLE "agent_finance_transaction" DROP COLUMN IF EXISTS "agent_job_id";
ALTER TABLE "agent_finance_tax_form" DROP COLUMN IF EXISTS "agent_job_id";
ALTER TABLE "agent_finance_receipt" DROP COLUMN IF EXISTS "agent_job_id";
