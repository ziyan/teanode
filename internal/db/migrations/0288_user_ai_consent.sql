-- When a person agreed that the assistant may send what it works with (what
-- they type, their files, and what it reads for a request) to the AI
-- provider the server's operator configured. Empty means they have not
-- agreed, which is every account until it is asked once: nothing of theirs
-- goes to a provider while it is empty. Withdrawing empties it again.
ALTER TABLE "user" ADD COLUMN "ai_consent_at" timestamptz;
