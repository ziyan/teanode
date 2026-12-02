-- The server no longer keeps a person's agreement to send their data to the AI
-- services: each phone app remembers on its own device that the person
-- tapped Continue. The two columns 0288 added hold nothing the server reads.
ALTER TABLE "user" DROP COLUMN "ai_consent_providers";
ALTER TABLE "user" DROP COLUMN "ai_consent_at";
