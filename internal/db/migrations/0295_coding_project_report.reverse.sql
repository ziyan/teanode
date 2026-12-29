DROP TABLE IF EXISTS "coding_project_sample";
ALTER TABLE "coding_project"
    DROP COLUMN IF EXISTS "reported_at",
    DROP COLUMN IF EXISTS "uploading_picture_attachment_id",
    DROP COLUMN IF EXISTS "picture_attachment_id",
    DROP COLUMN IF EXISTS "next_text",
    DROP COLUMN IF EXISTS "project_steps",
    DROP COLUMN IF EXISTS "headline_text",
    DROP COLUMN IF EXISTS "progress_fraction";
