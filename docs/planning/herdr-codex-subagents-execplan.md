# Show Codex subagents in Coding

This ExecPlan tracks how the computer client reads the agents that an interactive Codex session starts. The dashboard, phone apps, command line, and agent tool already share a subagent response. Populate it for Codex as part of the same action.

## Progress

- [x] Compare the Codex and Claude Code history records and locate the shared subagent response.
- [x] Read Codex child IDs and activity from the parent history.
- [x] Enrich confirmed children from their own histories and return nested agents.
- [x] Verify the result against invented transcripts and the existing computer action.
- [x] Cover the legacy activity format, reused agents, and parents of agents used by the current request.

## Surprises & Discoveries

Codex can report the same child thread more than once as it starts, receives input, completes work, or is stopped. The activity record ID belongs to the event. The child thread ID is stable. The child's own history records its immediate parent, role, and tool calls.

## Decision Log

Discover child IDs from the parent's records. This avoids scanning every user session for relationships. Open a child history only when its metadata agrees with the parent that reported it. Use both recent activity records and the older agent tool records. A child that has finished can receive new work, so newer lifecycle records take precedence.

Show the current request's agents and any older agents still running. Apply the existing sort order and page size so the shared views continue to show the same tree.

## Plan of Work

Add the Codex reader in `internal/computer/herdr_codex_subagents.go` and call it from `Herdr.subagents` in `internal/computer/herdr.go`. Share the ordering and pagination in `internal/computer/herdr_subagents.go`. Update the existing tool description and Coding documentation.

## Validation and Acceptance

Run `go test -race ./internal/computer ./internal/agent/tools/computer` and the CLI subagent tests. Verify nested children, completed and interrupted children, incomplete histories, and selection of the latest request. On a Codex pane that has started agents, run `teanode computer herdr subagents <pane>` and check that the agents from its history appear.

## Outcomes & Retrospective

Race tests, command line tests, and both Go builds passed. The reader found subagents in live Codex histories. Tests check that a message to a peer leaves the parent-child tree intact and that a partial append is read once it is complete.
