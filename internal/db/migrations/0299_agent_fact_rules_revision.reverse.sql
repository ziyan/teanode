DROP INDEX "agent_fact_rules_due";
CREATE INDEX "agent_fact_version" ON "agent_fact" ("agent_id", "version");
ALTER TABLE "agent_fact" DROP COLUMN "rules_revision";
