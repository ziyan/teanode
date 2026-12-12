# Read Codex turns and answer queued questions in herdr

This ExecPlan tracks the changes to the computer program that serves the Coding page, command line, and agent tool.

## Purpose

A person can read the turns in a Codex pane and answer each pending question from TeaNode. Opening another Codex pane in the same directory should leave an already identified pane readable. Answering one queued question should leave the next question available.

## Progress

- [x] Compare the Codex terminal layouts and history records with the existing herdr integration.
- [x] Keep pane bindings and let explicit resume IDs resolve before directory matching.
- [x] Read queued questions from Codex history and submit answers through the visible editor.
- [x] Run the focused regression tests and verify a read against a local herdr socket.
- [x] Run the computer package with the race detector and complete repository checks.
- [x] Verify the review changes for a question that already has a draft or closes during paste.
- [x] Submit a free-text reply and a numbered choice in a real Codex terminal using an isolated test server.

## Surprises & Discoveries

Codex can run the session hook in a shared app server whose environment names another pane. Codex also keeps asynchronous questions in a terminal editor separate from its normal composer. The history records the individual questions under an agent message and records a reply with the ID of the question it answers.

## Decision Log

Keep the existing conservative directory matching for unidentified panes. An explicit resume ID or a previously identified session in the same running process can supply a binding while multiple panes share the directory.

Use the visible terminal to confirm which question is active before pressing answer keys. Reading the session leaves the terminal alone. When an answer is requested, open the editor with the shortcut it shows and verify the question before typing.

Check a free-text answer again after pasting, since another client can close the editor while the paste is being handled. Keep a question visible while it has a draft, and leave that draft for the person to finish.

## Plan of Work

Update the session lookup in `internal/computer/herdr_codex_session.go`. Read per-question history records in `internal/computer/herdr_transcript.go`. Integrate the terminal checks in `internal/computer/herdr.go` and keep Codex-specific behavior in its own file. The shared computer actions use the existing request and response fields.

## Validation and Acceptance

Run `go test -race ./internal/computer` from the checkout root. The herdr tests use a temporary Unix socket and invented transcripts. Exercise a collapsed editor, multiple questions, a changed editor, and competing panes. Use the same session lookup and transcript reader against the local herdr socket to verify that a live Codex pane returns turns.

## Outcomes & Retrospective

The computer tests passed with the race detector, the command line herdr tests passed, and both binaries built. A read-only check returned turns from live Codex panes. The answer tests exercise the socket requests against recorded screen layouts and invented question text. An isolated Codex run submitted both answer types and showed both replies in its transcript.
