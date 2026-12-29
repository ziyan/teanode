-- What a project's lead reports of it, for the person to see at a glance: how
-- far it is, one sentence, its main steps, what is next, and a picture.
-- docs/subsystems/coding-team.md.
ALTER TABLE "coding_project"
    ADD COLUMN "progress_fraction"                double precision CHECK ("progress_fraction" >= 0 AND "progress_fraction" <= 1),
    ADD COLUMN "headline_text"                    text                   NOT NULL DEFAULT '',
    ADD COLUMN "project_steps"                    jsonb                  NOT NULL DEFAULT '[]',
    ADD COLUMN "next_text"                        text                   NOT NULL DEFAULT '',
    ADD COLUMN "picture_attachment_id"            character varying(32)  NOT NULL DEFAULT '',
    -- The picture whose bytes are still to come; it takes the place of the
    -- other once they are there.
    ADD COLUMN "uploading_picture_attachment_id"  character varying(32)  NOT NULL DEFAULT '',
    ADD COLUMN "reported_at"                      timestamp with time zone;

-- How a project stood every few minutes, kept for days: what changed since the
-- person last looked, and a graph of the past day.
CREATE TABLE "coding_project_sample" (
    "id"                     character varying(32)    NOT NULL PRIMARY KEY,
    "project_id"             character varying(32)    NOT NULL REFERENCES "coding_project" ("id") ON DELETE CASCADE,
    "sampled_at"             timestamp with time zone NOT NULL,
    "session_count"          integer                  NOT NULL,
    "working_session_count"  integer                  NOT NULL,
    "progress_fraction"      double precision
);
CREATE INDEX "coding_project_sample_moment" ON "coding_project_sample" ("project_id", "sampled_at");
