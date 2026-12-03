ALTER TABLE "user" ADD COLUMN "ai_consent_at" timestamptz;
ALTER TABLE "user" ADD COLUMN "ai_consent_providers" text NOT NULL DEFAULT '';
