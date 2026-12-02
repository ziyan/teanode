-- The usage counters keep their wider "kind": narrowing it would have to drop or
-- merge rows of the hourly counters, and an older binary reads a wider column
-- as well as a narrow one.
UPDATE "agent_conversation" SET "surface" = '' WHERE char_length("surface") > 16;
ALTER TABLE "agent_conversation" ALTER COLUMN "surface" TYPE character varying(16);
UPDATE "agent_conversation" SET "job_kind" = '' WHERE char_length("job_kind") > 16;
ALTER TABLE "agent_conversation" ALTER COLUMN "job_kind" TYPE character varying(16);
DELETE FROM "agent_job" WHERE char_length("kind") > 16;
ALTER TABLE "agent_job" ALTER COLUMN "kind" TYPE character varying(16);
ALTER TABLE "user" DROP COLUMN IF EXISTS "photo_documents_backfilled_at";
DROP INDEX IF EXISTS "photo_documents_kept";
UPDATE "photo" SET "photo_document_kind" = 'none' WHERE "photo_document_kind" IN ('whiteboard', 'notes', 'document', 'paymentCard');
ALTER TABLE "photo" DROP CONSTRAINT IF EXISTS "photo_photo_document_kind_check";
ALTER TABLE "photo"
    DROP COLUMN IF EXISTS "document_kept_at",
    DROP COLUMN IF EXISTS "document_text",
    DROP COLUMN IF EXISTS "document_title",
    ADD CONSTRAINT "photo_photo_document_kind_check" CHECK ("photo_document_kind" IN ('', 'none', 'receipt', 'statement', 'taxDocument'));
