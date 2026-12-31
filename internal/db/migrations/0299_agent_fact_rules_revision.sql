ALTER TABLE "agent_fact" ADD COLUMN "rules_revision" integer NOT NULL DEFAULT 0;
DROP INDEX "agent_fact_version";
CREATE INDEX "agent_fact_rules_due" ON "agent_fact" ("agent_id", "rules_revision", "created_at", "id")
    WHERE "superseded_by" IS NULL AND NOT "dormant";
