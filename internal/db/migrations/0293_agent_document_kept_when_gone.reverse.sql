DROP INDEX IF EXISTS "agent_document_kept_when_gone";
ALTER TABLE "agent_document" DROP COLUMN IF EXISTS "is_container_gone";
ALTER TABLE "agent_document" DROP COLUMN IF EXISTS "is_kept_when_gone";
