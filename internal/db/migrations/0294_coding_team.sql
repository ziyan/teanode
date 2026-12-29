-- The person's coding sessions as a team: projects with a lead, the questions
-- that wait on the person, work on its way into a session, and the permission
-- prompts TeaNode answered by itself. docs/subsystems/coding-team.md.
CREATE TABLE "coding_project" (
    "id"                                   character varying(32)    NOT NULL PRIMARY KEY,
    "agent_id"                             character varying(32)    NOT NULL REFERENCES "agent" ("id") ON DELETE CASCADE,
    "project_name"                         text                     NOT NULL,
    -- Short and upper case; with a number it names a question, as in KIT-7.
    "project_key"                          character varying(12)    NOT NULL,
    -- What belongs to it: repositories (host/owner/name, or host/owner for
    -- everything under it), directories, or labels of herdr workspaces.
    "session_matches"                      text[]                   NOT NULL DEFAULT '{}',
    "lead_computer_name"                   text                     NOT NULL DEFAULT '',
    "lead_pane_id"                         character varying(128)   NOT NULL DEFAULT '',
    "lead_coding_session_id"               character varying(128)   NOT NULL DEFAULT '',
    "lead_working_directory"               text                     NOT NULL DEFAULT '',
    "lead_coding_agent_kind"               character varying(20)    NOT NULL DEFAULT '',
    "is_lead_kept_running"                 boolean                  NOT NULL DEFAULT false,
    "lead_missing_since"                   timestamp with time zone,
    "sort_order"                           integer                  NOT NULL DEFAULT 0,
    -- lead, session or nobody.
    "question_asker"                       character varying(20)    NOT NULL DEFAULT 'session',
    "questions_shown_most"                 integer                  NOT NULL DEFAULT 3,
    "last_question_number"                 integer                  NOT NULL DEFAULT 0,
    "common_questions"                     text[]                   NOT NULL DEFAULT '{}',
    -- How often the lead is asked for its status; 0 is never.
    "status_update_minutes"                integer                  NOT NULL DEFAULT 0,
    "status_asked_at"                      timestamp with time zone,
    "status_posted_at"                     timestamp with time zone,
    -- ask or always_yes.
    "command_prompt_policy"                character varying(20)    NOT NULL DEFAULT 'ask',
    "is_asking_before_delete"              boolean                  NOT NULL DEFAULT true,
    "is_asking_before_sudo_or_force_push"  boolean                  NOT NULL DEFAULT true,
    -- Figures the project's own sessions publish, label and value; TeaNode
    -- shows them and knows nothing of what they mean.
    "fact_rows"                            jsonb                    NOT NULL DEFAULT '[]',
    "facts_published_at"                   timestamp with time zone,
    "last_looked_at"                       timestamp with time zone,
    "created_at"                           timestamp with time zone NOT NULL,
    "modified_at"                          timestamp with time zone NOT NULL
);
CREATE UNIQUE INDEX "coding_project_key" ON "coding_project" ("agent_id", "project_key");

CREATE TABLE "coding_question" (
    "id"                       character varying(32)    NOT NULL PRIMARY KEY,
    "agent_id"                 character varying(32)    NOT NULL REFERENCES "agent" ("id") ON DELETE CASCADE,
    "project_id"               character varying(32)    NOT NULL REFERENCES "coding_project" ("id") ON DELETE CASCADE,
    "question_number"          integer                  NOT NULL,
    "question_text"            text                     NOT NULL,
    "question_detail"          text                     NOT NULL DEFAULT '',
    "suggested_answer"         text                     NOT NULL DEFAULT '',
    "answer_options"           text[]                   NOT NULL DEFAULT '{}',
    "is_urgent"                boolean                  NOT NULL DEFAULT false,
    -- Who asked, and who the answer goes back to.
    "asker_name"               text                     NOT NULL DEFAULT '',
    "asker_computer_name"      text                     NOT NULL DEFAULT '',
    "asker_pane_id"            character varying(128)   NOT NULL DEFAULT '',
    "asker_coding_session_id"  character varying(128)   NOT NULL DEFAULT '',
    -- waiting, answered or withdrawn.
    "question_status"          character varying(20)    NOT NULL DEFAULT 'waiting',
    "postponed_at"             timestamp with time zone,
    "notified_at"              timestamp with time zone,
    "answer_text"              text                     NOT NULL DEFAULT '',
    "answered_at"              timestamp with time zone,
    "answered_from"            text                     NOT NULL DEFAULT '',
    "delivered_at"             timestamp with time zone,
    "delivery_error"           text                     NOT NULL DEFAULT '',
    "created_at"               timestamp with time zone NOT NULL,
    "modified_at"              timestamp with time zone NOT NULL
);
CREATE UNIQUE INDEX "coding_question_number" ON "coding_question" ("project_id", "question_number");
CREATE INDEX "coding_question_waiting" ON "coding_question" ("agent_id", "question_status");
CREATE INDEX "coding_question_undelivered" ON "coding_question" ("answered_at") WHERE "question_status" = 'answered' AND "delivered_at" IS NULL;

CREATE TABLE "coding_assignment" (
    "id"                     character varying(32)    NOT NULL PRIMARY KEY,
    "agent_id"               character varying(32)    NOT NULL REFERENCES "agent" ("id") ON DELETE CASCADE,
    "computer_name"          text                     NOT NULL,
    "pane_id"                character varying(128)   NOT NULL,
    "pane_name"              text                     NOT NULL DEFAULT '',
    "task_name"              text                     NOT NULL DEFAULT '',
    "goal_text"              text                     NOT NULL DEFAULT '',
    "instruction_text"       text                     NOT NULL DEFAULT '',
    "is_goal_cleared"        boolean                  NOT NULL DEFAULT false,
    -- The session the work is handed from, when it is, and when it was asked
    -- for its note.
    "source_computer_name"   text                     NOT NULL DEFAULT '',
    "source_pane_id"         character varying(128)   NOT NULL DEFAULT '',
    "source_pane_name"       text                     NOT NULL DEFAULT '',
    "handoff_asked_at"       timestamp with time zone,
    -- waiting_for_handoff, waiting_for_idle, sent, failed or canceled.
    "assignment_status"      character varying(24)    NOT NULL,
    -- How many of its lines were typed already.
    "sent_step_count"        integer                  NOT NULL DEFAULT 0,
    "failure_text"           text                     NOT NULL DEFAULT '',
    "created_at"             timestamp with time zone NOT NULL,
    "modified_at"            timestamp with time zone NOT NULL,
    "sent_at"                timestamp with time zone
);
CREATE INDEX "coding_assignment_open" ON "coding_assignment" ("agent_id", "created_at") WHERE "assignment_status" IN ('waiting_for_handoff', 'waiting_for_idle');

-- A permission prompt TeaNode answered with yes, because the project says so.
CREATE TABLE "coding_prompt" (
    "id"             character varying(32)    NOT NULL PRIMARY KEY,
    "agent_id"       character varying(32)    NOT NULL REFERENCES "agent" ("id") ON DELETE CASCADE,
    "project_id"     character varying(32)    NOT NULL REFERENCES "coding_project" ("id") ON DELETE CASCADE,
    "computer_name"  text                     NOT NULL,
    "pane_id"        character varying(128)   NOT NULL,
    "pane_name"      text                     NOT NULL DEFAULT '',
    "prompt_text"    text                     NOT NULL,
    "answered_with"  text                     NOT NULL DEFAULT '',
    "created_at"     timestamp with time zone NOT NULL
);
CREATE INDEX "coding_prompt_project" ON "coding_prompt" ("project_id", "created_at" DESC);

-- What a session asked to be told of: that a session stops, any session of the
-- project it leads, or what becomes of a pull or merge request. TeaNode looks,
-- so that the session need not.
CREATE TABLE "coding_watch" (
    "id"                         character varying(32)    NOT NULL PRIMARY KEY,
    "agent_id"                   character varying(32)    NOT NULL REFERENCES "agent" ("id") ON DELETE CASCADE,
    -- Who is told.
    "watcher_computer_name"      text                     NOT NULL,
    "watcher_pane_id"            character varying(128)   NOT NULL,
    "watcher_coding_session_id"  character varying(128)   NOT NULL DEFAULT '',
    "watcher_name"               text                     NOT NULL DEFAULT '',
    -- session, project or change, and which one.
    "watch_kind"                 character varying(20)    NOT NULL,
    "project_id"                 character varying(32)    REFERENCES "coding_project" ("id") ON DELETE CASCADE,
    "target_computer_name"       text                     NOT NULL DEFAULT '',
    "target_pane_id"             character varying(128)   NOT NULL DEFAULT '',
    "target_name"                text                     NOT NULL DEFAULT '',
    "change_url"                 text                     NOT NULL DEFAULT '',
    -- How each thing watched stood when it was last looked at, by its key.
    "seen_states"                jsonb                    NOT NULL DEFAULT '{}',
    "last_told_at"               timestamp with time zone,
    "created_at"                 timestamp with time zone NOT NULL,
    "modified_at"                timestamp with time zone NOT NULL
);
CREATE INDEX "coding_watch_agent" ON "coding_watch" ("agent_id", "created_at");

-- How far a session says it is with its work: its own estimate, the last one.
CREATE TABLE "coding_progress" (
    "id"                 character varying(32)    NOT NULL PRIMARY KEY,
    "agent_id"           character varying(32)    NOT NULL REFERENCES "agent" ("id") ON DELETE CASCADE,
    "computer_name"      text                     NOT NULL,
    "pane_id"            character varying(128)   NOT NULL,
    "coding_session_id"  character varying(128)   NOT NULL DEFAULT '',
    -- What the session was called then: under another name it does other work.
    "session_name"       text                     NOT NULL DEFAULT '',
    "progress_fraction"  double precision         NOT NULL CHECK ("progress_fraction" >= 0 AND "progress_fraction" <= 1),
    "progress_text"      text                     NOT NULL DEFAULT '',
    "reported_at"        timestamp with time zone NOT NULL
);
CREATE UNIQUE INDEX "coding_progress_pane" ON "coding_progress" ("agent_id", "computer_name", "pane_id");
