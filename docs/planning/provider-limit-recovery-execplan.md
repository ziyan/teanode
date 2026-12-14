# Work waits out a provider's limit and catches up after it

This ExecPlan is a living document. The sections Progress, Surprises &
Discoveries, Decision Log and Outcomes & Retrospective are kept up to date as
work proceeds, following `~/.claude/PLAN.md`.

## Purpose / Big Picture

A model provider can stop taking requests for hours or days: a subscription
plan's allowance is spent until its window turns over, or an API account runs
out of credit. Today the server cannot tell this apart from any other error.
Every queued job retries on its own ladder (1 minute, 5, 15, an hour, 4 hours)
and is given up as dead after about five hours and twenty minutes, so a limit
that lasts longer loses the work: mail that is never sorted, photos never
described, recordings marked uncertain and never transcribed, a scheduled goal
that skips its time, and a person's message that is never answered.

After this change a refusal for want of allowance is recognised, the provider
is held back until the time it gave, and work waits for that time without a
mark against it. Nothing is given up because of a limit. When the allowance
returns, the waiting work runs, and sweeps catch up on everything that arrived
in the meantime, however long the limit lasted. A person who writes while the
provider is held back is told when it will be answered, and it is answered
then without being sent again. The settings pages show which provider is held
back and until when, and dead jobs can be retried all at once.

Decided with the person: wait for the reset rather than fall back to a paid
model; catch up on everything missed, not a recent window.

## Progress

- [x] (2026-12-07) Milestone 1: the llm package recognises a limit and holds the provider back (`hold.go`).
- [x] (2026-12-07) Milestone 2: the queue defers work on a limit; the agent loop keeps the error's type (`Event.Err`).
- [x] (2026-12-07) Milestone 3: recordings, terms, goals, speak-first, dreams, ingest, categorize, voice and titles wait instead of losing work.
- [x] (2026-12-07) Milestone 4: catch-up sweep for mail triage, mail vectors and photo vectors (`catch_up.go`).
- [x] (2026-12-07) Milestone 5: a person's message is answered after the limit (`answer_later.go`).
- [x] (2026-12-07) Milestone 6: GraphQL, CLI, dashboard, iPhone, Android, docs; retry all dead jobs.
- [ ] Review, CI, deploy.

## Surprises & Discoveries

- Observation: when a mailbox was granted is not recorded anywhere.
  Evidence: no field on the mailbox's agent source; the catch-up takes the
  mailbox's first insight as the grant for backfill modes other than `all`
  (its first vector, for embedding).
- Observation: nothing stopped an automatic reply to old mail.
  Evidence: `replyRefusal` had no age check; a long limit would have ended in
  replies to mail days old. Unasked replies now stop at two days.
- Observation: the embedding catch-up has no grant time to bound it by on a
  mailbox that searches but does not triage, so it uses the mailbox's first
  vector instead (see `queueEmbeddingCatchUp`).

## Decision Log

- Decision: the hold lives in the llm Registry, per provider, in memory.
  Rationale: one server process holds every call; after a restart the first
  refused call sets the hold again, which costs one request.
- Decision: a limit never counts as a job failure; the job is requeued for the
  provider's reset time plus a spread of up to a minute.
  Rationale: a limit is not the work going wrong, and a ladder that ends in
  dead is what lost the work.
- Decision: an account out of credit is asked again every 30 minutes.
  Rationale: no reset time is given; someone may pay at any moment.
- Decision: a 429 with neither a reset time nor out-of-credit words is held for
  its Retry-After, or one minute when none is given.
- Decision (review): such a plain rate limit holds only the model it was
  answered for; a plan's spent window, a 402 and an account out of credit hold
  the whole provider.
  Rationale: providers count requests per model, and one hold for the whole
  provider let a rate limit on the embedding model refuse every chat turn.
- Decision (review): a 429 saying one request is larger than the per-minute
  allowance ("Request too large ... tokens per min") is not a limit.
  Rationale: the same request is refused after every reset, so it would be
  requeued for ever and hold the model each time.
- Decision (review): a job claimed more than 500 times and made more than two
  days ago takes the retry ladder for its next limit.
  Rationale: a backstop for a refusal that never passes; both bounds have to
  hold so that a wait for a weekly window, or a few busy hours, still waits.
- Decision (review): the catch-up also leaves out mail received before its
  boundary, not only mail added before it.
  Rationale: a folder move or an IMAP import gives old mail a new mailbox
  item.
- Decision (review): retrying every dead job at once reaches only jobs that
  died in the last seven days, and leaves out `send`, `reply`, `alert`,
  `speak_first`, `goal` and `answer_later` unless the kind is named.
  Rationale: a weeks-old dead send would otherwise send its mail now.
- Decision: a recording chunk refused before any work gets a new attempt state,
  `refused`, which does not count toward the chunk's six attempts.
  Rationale: an account out of credit is asked every 30 minutes, which would
  otherwise use the six attempts up in three hours.
- Decision: the note to a person whose message waits is written by the server
  in their time zone, as prose with no note kind, so every client shows it.
- Decision: the answer after a limit runs on the model the message was refused
  on, with the permissions, read-only flag and tool lists of that request, and
  never on another model. They are kept on the note (`Usage.AnswerLaterTurn`,
  not sent to clients), since a job row has nowhere to carry them. A message
  with no such record is not answered: the person is told to ask again.
  Rationale: a deferred answer must not gain rights or go to a paid model the
  person chose not to fall back to.

## Context and Orientation

- `internal/llm/llm.go`: `APIError`, `IsOutOfCreditError` (API credit words only).
- `internal/llm/codex.go`: the ChatGPT plan provider. `refused()` reads
  `error.resets_at` and only appends it to the message. `plan_usage.go` reads
  the plan's windows and their reset times from headers.
- `internal/llm/registry.go`: `ForWork`, `ForModel`, `Embedding`,
  `TranscribingFor` (`transcription.go`), `DecidingFor` hand out clients.
- `internal/llm/limit.go`: `LimitError`, `LimitOf`, `ProviderLimit`.
- `internal/agent/job_policy.go`: `outcomeForJob` and `retryLadder`.
- `internal/agent/thinking.go`, `ask.go`: a model error crosses the turn as
  `Event.Error`, a string, and loses its type.
- Handlers that lose work on a refusal: `recording.go` (marks the attempt
  uncertain), `recording_terms.go`, `goal.go` and `goal_times.go` (set times
  move on and forget their mail), `dream_request.go`/`dream_digest.go`,
  `categorize.go`, `voice_message.go` (gives up after 30 minutes),
  `ingest.go`/`ingest_embedding.go` (retries every 20 seconds),
  `graph_embedding.go` (`meaningOf` returns nil, the photo keeps no vector).
- `internal/agent/triage.go`: `runBackfill` is the only caller of
  `ListMailWithoutInsight`, and runs only when a mailbox is granted.

## Plan of Work

Milestone 1. In `internal/llm`, give `APIError` a `ResetsAt time.Time` and a
`RetryAfter time.Duration`, set by each provider from what it was told:
Codex `error.resets_at` (and, failing that, the reset of a plan window at
100 percent), the `Retry-After` header on OpenAI, Anthropic and Gemini
answers, Gemini's `retryDelay`. Add `limitFor(provider string, err error, now)
*LimitError` that classifies: a 429 or 402, or the out-of-credit words. Each
`providerEntry` gets a hold (mutex, until, isOutOfCredit, message). The
clients handed out by `ForWork`, `ForModel`, `Embedding`, `TranscribingFor`
and `DecidingFor` are wrapped: while held, a call returns the LimitError
without a request; a refusal that classifies as a limit sets the hold and
returns the LimitError wrapping the original error. Streams are wrapped so an
error event is classified the same way. `Registry.ProviderLimits(now)` lists
the holds in force.

Milestone 2. `outcomeForJob` reads `llm.LimitOf(err)` first: the job goes back
in the queue with `NotBefore` at `Until` plus a spread of up to a minute,
`FailureCount` unchanged, and the error message kept. The turn's error event
carries the error itself (`Event.Err`), and `think` wraps it with `%w`, so
the type reaches the queue.

Milestone 3. Each handler listed above returns the LimitError rather than
swallowing it or marking the item lost: a recording attempt refused before
any work is not uncertain and is tried again; a goal on set times keeps its
occurrence and its mail; a dream cut short by a limit stops at once, is not
counted as the night's dream, and comes back at the reset; categorize, terms,
voice transcription and ingest wait for the reset; a photo described while
the embedding provider is held keeps its description and gets its vector
from a sweep.

Milestone 4. A sweep every ten minutes, while the triage provider is not
held, queues triage for mail of granted mailboxes with triage on and no
insight, newest first, in batches, skipping messages with a dead triage job
and respecting the mailbox's backfill setting for mail from before the grant.
A sweep fills in missing photo vectors the same way.

Milestone 5. A person's turn that fails on a limit writes a note saying when
it will be answered, and queues an `answer_later` job for `Until`. The job
carries the turn on (as `resume.go` does for a turn cut by a restart) if the
conversation still ends on that person's message.

Milestone 6. GraphQL: each provider in the agent settings gains
`limitedUntil` and `isOutOfCredit`; a `retryAgentJobs(kind)` mutation retries
every job that died in the last seven days (of a kind; without one, not the
kinds that send something). The dashboard's provider settings and plan usage
show "Out of allowance until 14:05" or "Out of credit"; the dead-letter list
gets "Retry all". The same on the iPhone (`ManageServerViews.swift`,
`OversightViews.swift`), Android (`AgentProviderScreens.kt`,
`AgentRunsScreen.kt`), and the CLI (`teanode agent jobs retry --all`, the
provider listing). Docs in `docs/subsystems/` say how a limit is handled.

## Validation and Acceptance

- Unit tests in `internal/llm` with an httptest server answering 429 with a
  reset time: the second call makes no request and returns a LimitError;
  after the time passes, the call goes through.
- `outcomeForJob` with a LimitError: queued, not before the reset, no failure.
- Handler tests with a provider that refuses: the item is not marked lost and
  runs after the hold.
- `make lint-ci`, `make test` for the touched packages, `npx tsc` in `web/`,
  iOS and Android builds in CI.
