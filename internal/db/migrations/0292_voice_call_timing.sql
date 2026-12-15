-- Natural voice calls.
--
-- "last_spoken_at" on a conversation is when a turn in it was last spoken on
-- a call: a turn woken there soon after by finished background work is
-- written for the ear, since it is likely read aloud.
ALTER TABLE "agent_conversation" ADD COLUMN "last_spoken_at" timestamp with time zone;

-- Where the time went in a spoken turn, measured by the client that played
-- it: from when the person stopped talking to when they heard the answer.
-- Each wait is in milliseconds, null when the client did not see that step
-- (a turn that said nothing, or a call that ended first). Kept 30 days.
CREATE TABLE "agent_voice_turn_timing" (
    "id"                  character varying(32)    NOT NULL PRIMARY KEY,
    "agent_id"            character varying(32)    NOT NULL REFERENCES "agent" ("id") ON DELETE CASCADE,
    "agent_run_id"        character varying(32)    NOT NULL DEFAULT '',

    -- The spoken surface: voice (the drawer), ios_voice or android_voice.
    "surface"             character varying(16)    NOT NULL,

    -- The person stopped talking, to the final transcript.
    "transcript_wait_ms"  integer,
    -- The final transcript, to the turn having begun.
    "send_wait_ms"        integer,
    -- The turn having begun, to the first words of the answer.
    "first_words_wait_ms" integer,
    -- The first words, to the first of the answer being heard.
    "speech_wait_ms"      integer,
    -- The person stopped talking, to the first of the answer being heard.
    "answer_wait_ms"      integer,
    -- The person stopped talking, to the first sound the client made by
    -- itself (an acknowledgement); null when it made none.
    "cue_wait_ms"         integer,

    "created_at"          timestamp with time zone NOT NULL
);

CREATE INDEX "agent_voice_turn_timing_agent" ON "agent_voice_turn_timing" ("agent_id", "created_at" DESC);
