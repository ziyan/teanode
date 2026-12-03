-- When a person agreed that the assistant may send what it works with (what
-- they type, their files, and what it reads for a request) to the AI services
-- the server's operator configured, and which services those were. Empty
-- means they have not agreed, which is every account until it is asked once:
-- nothing of theirs goes to a service while it is empty. A service the
-- operator adds later is not in the list, and the person is asked again.
-- Withdrawing empties both.
--
-- The services are one identity per line (kind, then @ and the host when the
-- service is reached at a configured address).
ALTER TABLE "user" ADD COLUMN "ai_consent_at" timestamptz;
ALTER TABLE "user" ADD COLUMN "ai_consent_providers" text NOT NULL DEFAULT '';
