ALTER TABLE coding_project ADD COLUMN allowed_account_keys text[],
    ADD COLUMN dismissed_suggestions text[];
ALTER TABLE coding_assignment ADD COLUMN transfer jsonb;
CREATE INDEX coding_assignment_awaiting_id ON coding_assignment (sent_at)
    WHERE transfer ->> 'IsAwaitingSessionID' = 'true';
CREATE TABLE coding_ready (
    agent_id varchar(32) NOT NULL REFERENCES agent(id) ON DELETE CASCADE,
    project_id varchar(32) NOT NULL REFERENCES coding_project(id) ON DELETE CASCADE,
    change_url text NOT NULL,
    head_commit text NOT NULL,
    proof_text text NOT NULL,
    computer_name text NOT NULL,
    pane_id text NOT NULL,
    coding_session_id text NOT NULL,
    ready_state text NOT NULL,
    inbox_id text NOT NULL,
    PRIMARY KEY (agent_id, change_url)
);
