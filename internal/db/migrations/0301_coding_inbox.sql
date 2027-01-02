ALTER TABLE coding_project ADD COLUMN lead_message_minutes integer NOT NULL DEFAULT 10 CHECK (lead_message_minutes BETWEEN 0 AND 1440);

CREATE TABLE coding_lead_message (
    id varchar(32) PRIMARY KEY,
    project_id varchar(32) NOT NULL REFERENCES coding_project(id) ON DELETE CASCADE,
    sender_name text NOT NULL,
    message_text text NOT NULL,
    is_urgent boolean NOT NULL,
    is_status_request boolean NOT NULL,
    created_at timestamptz NOT NULL,
    told_at timestamptz
);
CREATE INDEX coding_lead_history ON coding_lead_message(project_id, created_at);
CREATE INDEX coding_lead_waiting ON coding_lead_message(project_id) WHERE told_at IS NULL;
CREATE UNIQUE INDEX coding_lead_status ON coding_lead_message(project_id) WHERE is_status_request AND told_at IS NULL;

CREATE TABLE coding_usage_sample (
    agent_id varchar(32) NOT NULL REFERENCES agent(id) ON DELETE CASCADE,
    account_key text NOT NULL,
    window_minutes integer NOT NULL,
    resets_at timestamptz NOT NULL,
    observed_at timestamptz NOT NULL,
    used_percent double precision NOT NULL,
    PRIMARY KEY (agent_id, account_key, window_minutes, observed_at)
);
CREATE INDEX coding_usage_age ON coding_usage_sample(observed_at);
