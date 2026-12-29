CREATE TABLE "agent_channel" (
    "id"           character varying(32)    NOT NULL PRIMARY KEY,
    "created_at"   timestamp with time zone NOT NULL,
    "modified_at"  timestamp with time zone NOT NULL,
    "agent_id"     character varying(32)    NOT NULL REFERENCES "agent" ("id") ON DELETE CASCADE,
    "kind"         character varying(16)    NOT NULL,
    "token"        text                     NOT NULL DEFAULT '',
    "bot_name"     character varying(200)   NOT NULL DEFAULT '',
    "linked_id"    character varying(200)   NOT NULL DEFAULT '',
    "linked_name"  character varying(200)   NOT NULL DEFAULT '',
    "link_code"    character varying(16)    NOT NULL DEFAULT '',
    "enabled"      boolean                  NOT NULL DEFAULT TRUE,
    "last_error"   text                     NOT NULL DEFAULT '',
    "last_seen_at" timestamp with time zone,
    "claimed_by"    character varying(200)   NOT NULL DEFAULT '',
    "claimed_until" timestamp with time zone,
    UNIQUE ("agent_id", "kind")
);
ALTER TABLE "agent_channel" ADD COLUMN "linked_sender_id" character varying(200) NOT NULL DEFAULT '';
ALTER TABLE "agent_channel" ADD COLUMN "linked_sender_name" character varying(200) NOT NULL DEFAULT '';
ALTER TABLE "agent_channel" ADD COLUMN "relayed_through" character varying(32) NOT NULL DEFAULT '';
