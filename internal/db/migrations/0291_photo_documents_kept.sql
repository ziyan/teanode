-- A photo of a whiteboard, notes or a paper document is kept as a document.
--
-- "photo_document_kind" gains 'whiteboard', 'notes' and 'document', which are
-- kept, and 'paymentCard', which is recognized so that it is left alone.
-- "document_title" and "document_text" are what the transcription job wrote
-- (empty when the photo is not kept), and "document_kept_at" is when, null
-- while it is not kept. "photo_documents_backfilled_at" on the account is the
-- claim of the one-time pass over photos described before this existed.
ALTER TABLE "photo" DROP CONSTRAINT IF EXISTS "photo_photo_document_kind_check";
ALTER TABLE "photo"
    ADD CONSTRAINT "photo_photo_document_kind_check" CHECK ("photo_document_kind" IN
        ('', 'none', 'receipt', 'statement', 'taxDocument', 'whiteboard', 'notes', 'document', 'paymentCard')),
    ADD COLUMN "document_title" text NOT NULL DEFAULT '',
    ADD COLUMN "document_text" text NOT NULL DEFAULT '',
    ADD COLUMN "document_kept_at" timestamptz;

ALTER TABLE "user" ADD COLUMN "photo_documents_backfilled_at" timestamptz;

-- The Documents list: the kept photos of a person, newest first.
CREATE INDEX "photo_documents_kept" ON "photo" ("user_id", (COALESCE("taken_at", "created_at")) DESC) WHERE "document_kept_at" IS NOT NULL;

-- The job that transcribes a photo, transcribe_photo_document, has a longer
-- name than the 16 characters the columns that hold a job's kind were made
-- for: the queue, the usage counters and the runs, which name their surface by
-- their kind too.
ALTER TABLE "agent_job" ALTER COLUMN "kind" TYPE character varying(40);
ALTER TABLE "agent_usage" ALTER COLUMN "kind" TYPE character varying(40);
ALTER TABLE "agent_conversation" ALTER COLUMN "job_kind" TYPE character varying(40);
ALTER TABLE "agent_conversation" ALTER COLUMN "surface" TYPE character varying(40);
