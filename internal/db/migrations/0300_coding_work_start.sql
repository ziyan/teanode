-- fresh or continue; empty for a session that had done nothing yet.
ALTER TABLE "coding_assignment" ADD COLUMN "coding_work_start" character varying(24) NOT NULL DEFAULT '';
