# Ask before personal data goes to an AI service

This ExecPlan is a living document, kept as described in `~/.claude/PLAN.md`. The sections Progress, Surprises and Discoveries, Decision Log and Outcomes are kept up to date as the work proceeds.

## Purpose / Big Picture

TeaNode's assistant works by sending a person's words, attachments and what it reads for a request to the AI service the server's operator configured (OpenAI, Anthropic, Google, a model the operator runs, and so on). The apps never talk to a provider themselves; only the server does. Apple's App Review (guideline 5.1.2(i)) asks that the app obtain the person's explicit consent before their personal data is sent to a third-party AI service, and today it does not.

After this change every account is asked once, and nothing of theirs goes to an AI service until they say yes. The answer is stored on the account on the server, so the dashboard, the iPhone app and the Android app ask once between them. The screen lists the AI services this server's operator configured and enabled, each with what this server uses it for and a link to the company's privacy policy, says in plain words what is sent (what they type, what they attach, and what the assistant reads to answer a request: mail, calendar, contacts, notes, documents, photos, finance, location visits, health records, recordings it transcribes), says nothing is sent for advertising, and offers Allow and Not now. Settings shows the state and a Withdraw button, which also turns the person's agent off.

To see it working: sign in to a server with a model configured as an account that has not agreed, open the dashboard or a phone app, and observe the dialog or sheet at once; press Not now and send a message, and observe the dialog again; press Allow and send a message, and observe the answer. In Settings under the agent, press Withdraw and observe the agent switch off. On the command line, `teanode user ai-consent` says the same, and `teanode agent chat` before agreeing prints where to agree.

## Progress

- [x] Server: migration 0288 (`user.ai_consent_at`), `models.User.AIConsentAt`, `db` mapping, the reverse-migration test.
- [x] Server: GraphQL `ReadAIConsent`, `GiveAIConsent`, `WithdrawAIConsent` with the provider names; Withdraw turns the agent off and cancels its queued work.
- [x] Server: enforcement at `Agent.Ask`, `Agent.execute`, `RequireBudget`, `Agent.embed` and the search by meaning; Go tests for a refused turn, a waiting job and a job that runs after agreeing.
- [x] Test databases: accounts start as having agreed unless named with `dbtest.UnconsentedUsernamePrefix`.
- [x] Command line: `teanode user ai-consent [show|allow|withdraw]`, the explanation on a refused turn, `docs/reference/command-line.md`, the parity test.
- [x] Dashboard: the dialog, the Settings row, the listener for a refused turn; en, zh and ja; tests.
- [x] iPhone: the Kit calls and tests, the sheet, the Settings section, the demo data and the CI photographs; en, ja and zh-Hans (written without a compiler, see Outcomes).
- [x] Android: the kit calls and tests, the sheet, the Settings rows, the demo answers, the screenshot test; en, ja and zh-CN (written without a compiler, see Outcomes).
- [x] Documentation: `docs/subsystems/agents.md`, this plan.
- [x] Second round (owner's requirement): the screen reflects the services the operator actually configured, with their uses and privacy links; what was agreed to is stored, so a service added later asks again; a server with no service never asks.
- [x] Third round (owner's requirement): asked as soon as the app opens, and only of somebody with an assistant.
- [x] Fourth round (owner's decision, 2026-12-02): nothing is stored or enforced on the server. `ReadAIConsent` only lists the services with `providerKeys`; each phone app remembers the agreement on its device; the dashboard does not ask; `GiveAIConsent`, `WithdrawAIConsent` and the enforcement are removed; migration 0290 drops the columns; the command line only lists.
- [ ] Review, a pull request, CI screenshots looked at, deploy (the server first, then the apps).

## Surprises and Discoveries

- Observation: model calls are made from dozens of places (about forty call sites of the registry), so a gate at the registry would need the person in every call. Nearly all of them are one of two entries: `Agent.Ask` (every turn, including the ones the agent starts for the person) and `Agent.execute` (every background job). The rest are calls on a request, and all of them pass `RequireBudget` first.
  Evidence: `grep -rn "ForWork(\|Embedding()\|TranscribingFor(" internal` and the 33 callers of `RequireBudget`.

- Observation: every test fixture creates accounts through `CreateUser`, hundreds of them, and none of them has agreed, so the first run of the agent package failed in sixty tests that are about something else.
  Evidence: the first run of `go test ./internal/agent/`. The fix is one trigger in `dbtest.AcquireDatabase`, with an opt-out name for the tests that are about not having agreed.

## Decision Log

- Decision: the agreement is a nullable timestamp on the account, `ai_consent_at`, with no backfill.
  Rationale: the owner decided that every account, existing ones included, is asked once. A time says when as well as whether, and withdrawing sets it to null.
  Date: 2026-12-01.

- Decision: background jobs of a person who has not agreed are deferred for a minute, not failed and not cancelled.
  Rationale: the owner asked for them to wait and resume once the person agrees. A deferral is what the worker already does for a budget that is spent and for mailboxes that are off: the job stays queued with no mark against it, and it is not logged each time. Only the job that sends an approved reply is exempt, since it calls no model.
  Date: 2026-12-01.

- Decision: a turn is refused with `ErrAIConsentRequired`, whose message begins `ai_consent_required`.
  Rationale: the clients recognize the refusal by that token in the GraphQL error message, the way the command line recognizes the tap-required phrase, so no new error channel is needed and an older client at least shows a readable sentence.
  Date: 2026-12-01.

- Decision: the person's agreement is given only by the person: `GiveAIConsent` is refused to an operator signed in as them, to a command the agent ran, and to a request with no credential of its own (the agent's operations). There is no agent tool for it. Withdrawing is allowed to anybody signed in as the person, since it only stops sending.
  Rationale: consent given by the model or by someone else is not consent. This is stricter than impersonation's rule that an operator can do whatever the person can, and deliberately so.
  Date: 2026-12-01.

- Decision: the providers are named by the company (`OpenAI`, `Anthropic`, `Google`, `TypeSafe`), once each, from the providers that the models section names and that are switched on, plus the voice provider; an OpenAI-compatible or Anthropic-compatible provider with a base address that is not the company's own is `isSelfHosted`, and the clients word it as "a model run by this server's operator".
  Rationale: the owner asked for human names derived from the configured kinds and for a self-hosted model to be named as such.
  Date: 2026-12-01.

- Decision: the clients ask when the assistant is first used (the drawer open on an agent that is on, the page of chats, an agent conversation opened on a phone) and whenever any turn is refused, never on launch. "Not now" is remembered until the app is reloaded or reopened.
  Rationale: the owner asked for the sheet before the assistant is first used. A refusal always asks, because the person has just tried to use it.
  Date: 2026-12-01.

- Decision: the command line is `teanode user ai-consent [show|allow|withdraw]`, not `teanode account ...`.
  Rationale: the person's own picture and units are already under `teanode user` (`user avatar`, `user update --units`) and there is no `account` command; the closest existing convention wins.
  Date: 2026-12-01.

- Decision: a member's turn in somebody else's chat is held to the agent owner's agreement only.
  Rationale: it is the owner's provider that receives it, and the member's own assistant does not run. Left as it is and said in `docs/subsystems/agents.md`.
  Date: 2026-12-01.

- Decision (replaces the first provider decision and the plain timestamp): the account stores the identities of the services the person agreed to beside the time (`user.ai_consent_providers`, one identity per line), where a service's identity is its kind plus `@` and the host of its configured address, or the kind alone for the company's own address. `config.Agent.ConsentProviders` derives the list from the enabled providers that some model role or the voice setting names, with what each is used for (codes: conversation, background, decisions, embeddings, transcription, voice) and, for a known company, a fixed table of its public privacy page. A person has agreed when they have agreed to every service in the list: adding a service asks everybody again and enforcement applies at once (every turn and job waits, not only work for the new service, because the model of a turn can be any of them); removing one asks nobody; a server with none configured asks nobody and refuses nothing. `isConsentNeeded` carries that to the clients, which draw the same list from the server and show the sheet only while it is true. The account a signed-in service runs under is not shown: the configuration holds it but nothing needs it on this screen.
  Rationale: the owner required the screen to name what this server really sends to, and consent to a service that was added later is not consent. Date: 2026-12-01.

- Decision: test databases give a new account the identities of every kind of service at the company's address and at this machine's own addresses, so that the fixtures that configure a fake model on a local port count as having agreed.
  Rationale: it keeps the agent's hundreds of fixtures about what they test; tests about asking name the account with `dbtest.UnconsentedUsernamePrefix`. Date: 2026-12-01.
- Decision (replaces asking when the assistant is first used): the dashboard and both apps ask as soon as they open on an account that has not agreed, not when a conversation or the drawer opens, since nearly every screen uses the assistant. "Not now" lasts until the app or page opens next; a refused turn still asks at once. The server's `isConsentNeeded` is true only for somebody who may use the assistant while it is on, so a person who only reads mail or chats is never asked.
  Rationale: the owner's report that the sheet only showed after opening the main chat. Date: 2026-12-02.

- Decision (replaces the stored agreement, the enforcement, the Withdraw and the dashboard screen): the agreement is remembered by each phone app on its device, and nothing is stored or enforced on the server. The server's `ReadAIConsent` returns `isConsentNeeded` (a service is used, the caller may use the assistant, their own agent is on) and the services with `providerKeys`; an app asks when it has not stored every key. The dashboard has no screen: whoever runs the server configures the services and already knows them. `GiveAIConsent`, `WithdrawAIConsent`, `ErrAIConsentRequired` and the checks in `Ask`, `execute`, `RequireBudget` and the embedding paths are removed, and the test databases no longer pre-agree accounts. Migration 0290 drops `user.ai_consent_at` and `user.ai_consent_providers` (0288 stays as applied, with its reverse). The command line is read-only. The trade-off, that background AI work no longer waits for anybody's agreement, was accepted by the owner.
  Rationale: a record on the server was more than the app review needs and tied every surface to one answer; the phone is where the person meets the screen. Date: 2026-12-02.

## Outcomes

Built on branch `feat/ai-consent`. Verified here: the Go tests of the packages touched, `go vet`, the web type check, lint and tests, and the checks of the iPhone sources that run under Node. Not verified here: the Swift and the Kotlin were written without a compiler and need the CI builds and the screenshots looked at (`ai-consent-light`, `ai-consent-dark`, `ai-consent-largest-text` from the iPhone job, the `consent-*` pictures from the Android job).

## Context and Orientation

A "turn" is one run of the assistant's loop for a message: `Agent.Ask` in `internal/agent/ask.go`. A "job" is a row in the agent's queue that a worker claims and runs: `Agent.execute` in `internal/agent/agent.go`, which finds the person's account and calls the handler registered for the job's kind. `RequireBudget` in `internal/agent/policy.go` is called before the first model call of a run and refuses when the day's budget is spent. GraphQL operations are methods of `*graph` in `internal/api/v1api/apigraph`, collected into the `Query` and `Mutation` interfaces in `schema.go`. The command line is `internal/cmd`, its client calls `internal/client`. The dashboard is `web/src`, with strings in `web/src/i18n/{en,zh,ja}.ts`. The iPhone app is `ios/` (`TeaNodeKit` for calls, `TeaNode/Sources` for screens, `Localizable.xcstrings` for strings); the Android app is `android/` (`kit` and `app`, strings under `app/src/main/res`).

## Plan of Work

The server comes first, since the apps read what it says. Migration `internal/db/migrations/0288_user_ai_consent.sql` adds the column; `internal/models/user.go` and `internal/db/database_user.go` carry it. `internal/agent/consent.go` holds `ErrAIConsentRequired`, `HasAIConsent` and the deferral; `Ask`, `execute`, `RequireBudget`, `embed` and `meaningSearch` ask it. `internal/api/v1api/apigraph/ai_consent.go` holds the three operations and the provider names. Then each surface: the command line (`internal/cmd/user_ai_consent.go`), the dashboard (`web/src/aiConsent.tsx`), the iPhone app (`AIConsentViews.swift`, `AIConsent.swift` in the Kit), the Android app (`consent/AIConsentViews.kt`, `kit/.../agent/AIConsent.kt`).

## Validation and Acceptance

Since the 2026-12-02 decision (see the Decision Log) the server only reads. From the repository root, with a PostgreSQL container for the tests (`TEANODE_TEST_DATABASE_HOST` set to its address):

    go test -mod=vendor ./internal/api/v1api/apigraph/ -run 'AIConsent|AIProviders|AnAssistant'
    go test -mod=vendor ./internal/db/migrations/ -run AIConsent
    go test -mod=vendor ./internal/cmd/ -run UserAIConsent

`ReadAIConsent` lists the services with their keys, asks only somebody with an assistant that is on, and the migration drops the two columns and its reverse brings them back empty. `make lint-ci` passes.

## Idempotence and Recovery

The migration adds a nullable column and its reverse drops it. Giving the agreement twice keeps the first time. Withdrawing twice is harmless. A deploy of the server before the apps is safe: an older app that does not know the sheet shows the refusal's sentence when a turn is refused, and the dashboard and the command line explain it.

## Interfaces and Dependencies

GraphQL, in `apigraph/ai_consent.go`: `ReadAIConsent` returns `AIConsentView { isConsentGiven, isConsentNeeded, consentedAt, providers { providerName, isSelfHosted, usedFor, privacyUrl, isNew } }`; `GiveAIConsent` and `WithdrawAIConsent` return the same. The refusal is an error whose message begins `ai_consent_required`. Go: `agent.ErrAIConsentRequired`, `agent.HasAIConsent(*models.User, *config.Agent)`, `config.Agent.ConsentProviders`, `models.User.HasAgreedTo`, `models.AIConsentRequiredToken`.
