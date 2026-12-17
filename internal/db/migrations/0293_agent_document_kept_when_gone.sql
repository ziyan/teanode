-- A document that outlives the container it was read from.
--
-- "is_kept_when_gone" marks a document whose source type's listing says
-- gone: keep: a conversation a coding assistant wrote to a file, which stays
-- once the file is deleted from the computer, since the agent's memory may hold
-- the only copy. "is_container_gone" says the pass that last began did not
-- list its file, and the sweep at the end of the pass leaves such a document;
-- a document whose container is still listed but no longer has it goes as
-- before.
ALTER TABLE "agent_document" ADD COLUMN IF NOT EXISTS "is_kept_when_gone" boolean NOT NULL DEFAULT false;
ALTER TABLE "agent_document" ADD COLUMN IF NOT EXISTS "is_container_gone" boolean NOT NULL DEFAULT false;

-- What the first page of a pass reads: only the marked documents of a source.
CREATE INDEX IF NOT EXISTS "agent_document_kept_when_gone" ON "agent_document" ("source_id") WHERE "is_kept_when_gone";

-- The conversations already read from the coding assistants' sources are
-- marked now, before their computers run a type that says gone: keep, so a
-- session file deleted in the meantime is not swept by the next pass. Their
-- notes and instructions are pages, not chat, and still go when deleted.
UPDATE "agent_document" SET "is_kept_when_gone" = true
WHERE "kind" = 'chat' AND NOT "is_kept_when_gone"
    AND "source_id" IN (SELECT "id" FROM "agent_source" WHERE "specification"->>'type' IN ('claude-code', 'codex'));
