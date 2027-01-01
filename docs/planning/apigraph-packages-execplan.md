# Split the GraphQL endpoint by area

Make each resolver, its arguments, results, state and tests easy to find
together under `internal/api/v1api/apigraph`. Keep one endpoint and the
same observable API.

## Progress

- [x] Measure the current files, typed references and generated schema.
- [x] Compare the schema and test inventory and resolve imported descriptions.
- [x] Prove the boundary with Health. Stop for review.
- [x] Move all remaining families in reviewed steps and verify each one.
- [x] Review the remaining wiring and repeat the measurements.

## Baseline and proposed owners

On the measured main tree, 182 production files contain 72,985 lines and
211 test files contain 51,314 lines and 866 top-level tests. Count physical
lines including comments and blanks, excluding subdirectories. Strip
`.go` and any trailing `_test`, then use the longest matching stem below,
either exact or followed by an underscore. This assigns every file once.
The numbers describe today's files. For example, source operations inside
`agent_graph.go` count toward memory until they move with their callers.

| Area | Responsibility | File stems | Go lines | Test lines | Tests |
| --- | --- | --- | ---: | ---: | ---: |
| endpoint | Request execution, schema, sockets and whole-client validation | `apigraph`, `schema`, `graph`, `websocket`, `socket_credential`, `clientqueries`, `client_documents`, `agentqueries`, `appdocuments`, `coding_team_documents`, `proposal_documents`, `skill_share_documents` | 1,770 | 2,952 | 36 |
| access | Principal, permissions, transaction access and errors | `authorize`, `unclaimed` | 475 | 433 | 5 |
| identity | Sign-in, delegation, consent, credentials and device setup | `session`, `passkey`, `oauth`, `impersonation`, `token`, `app`, `sync`, `ai_consent`, `device_setup` | 2,626 | 1,610 | 27 |
| accounts | Users, avatars, roles, groups, audit and delivery credentials | `user`, `role`, `group`, `audit`, `credential` | 1,819 | 674 | 12 |
| system | Server settings, service switches, storage, setup and releases | `server`, `settings`, `services`, `upgrade`, `app_update`, `storage_usage`, `assistant_setup` | 3,846 | 962 | 19 |
| routing | Domains, aliases, outbound delivery, reports, spam and rendering | `alias`, `domain`, `send`, `delivery`, `report`, `spam`, `layout`, `template`, `pattern` | 2,512 | 448 | 10 |
| mail | Message content, open tracking, sanitizing and remote images | `mail`, `content`, `mailopens`, `sanitize`, `images_listkey` | 1,154 | 639 | 23 |
| mailbox | Folders, messages, composition, rules, profiles and subscriptions | `mailbox`, `mailprogram` | 4,230 | 1,300 | 26 |
| contacts | Address books, circles, relationships, person cards and sharing | `contact`, `circle`, `relationship`, `person_card`, `sharing` | 3,939 | 3,549 | 74 |
| calendar | Events, invitations, requests and calendar sharing | `calendar` | 1,963 | 1,818 | 32 |
| organizer | Notes, reminders, shopping lists and store watches | `reminder`, `note`, `shopping` | 2,519 | 1,016 | 19 |
| health | Samples, routes, summaries and grants | `health` | 1,553 | 1,475 | 25 |
| journal | Entries, daily views, descriptions and writes | `journal` | 2,301 | 1,116 | 15 |
| location | Positions, visits, maps, places, travel and notifications | `location` | 4,786 | 3,534 | 82 |
| passwords | Vault operations, document accounting and response handling | `passwords` | 1,818 | 4,007 | 61 |
| photos | Library, albums, faces, sharing, places and media | `photo`, `place_provider` | 3,131 | 4,430 | 56 |
| recordings | Audio, live sessions, transcripts, speakers, playback and sharing | `recording` | 2,225 | 1,713 | 26 |
| chat | Conversations between people, calls, events and link previews | `chat`, `link_preview`, `voice_message` | 3,522 | 3,983 | 72 |
| assistant | Agent settings, administration, usage, billing and providers | `agent`, `agent_billed_usage`, `agent_billing`, `agent_model_entry`, `agent_picture`, `agent_provider_signin`, `agent_reply_cancel` | 1,799 | 720 | 9 |
| turns | Agent conversations, runs, files, voice and oversight | `agent_ask`, `agent_attachment`, `agent_reaction`, `agent_voice`, `agent_speak_first`, `oversight` | 3,516 | 1,475 | 24 |
| memory | Recall, graph pages, record links, evaluation, sharing and dreams | `agent_graph`, `agent_memory`, `agent_evaluation`, `agent_page_share`, `agent_dream`, `agent_overview` | 4,080 | 1,955 | 30 |
| sources | Collections, source types, credentials and document access | `agent_document`, `agent_documents`, `agent_source`, `agent_search` | 924 | 1,661 | 16 |
| feed | Cards, alerts, goals, ideas, interactions and background work | `agent_feed`, `agent_alert`, `agent_idea`, `agent_interaction`, `agent_goal`, `agent_background_work` | 2,697 | 1,692 | 25 |
| connections | Tool servers, permissions, reach and skill sharing | `agent_mcp`, `agent_connection`, `agent_reach`, `agent_skill`, `skill_share` | 2,501 | 1,333 | 34 |
| computers | Attached computers, shells, coding sessions, teams, phones and tabs | `agent_background`, `agent_herdr`, `agent_team`, `agent_coding`, `agent_computer`, `agent_tab`, `agent_phone` | 3,196 | 646 | 8 |
| finance | Accounts, transactions, budgets, assets, imports, tax and sharing | `agent_finance` | 7,486 | 5,741 | 92 |
| search | Search across services and matching snippets | `search` | 597 | 432 | 8 |

## Cross-area uses

Load the package and its tests with Go's `go/packages` in `LoadSyntax`
mode. In the in-package test variant, join `TypesInfo.Uses` to the
declaring object's file via `Fset`. Count each package-level `TypeName`
once per distinct consuming area, ignoring same-area uses and imports from
other packages. Separate test files before counting. This measures explicit
type references. Method calls, inferred values and fields also matter when
extracting a receiver.

There are 1,348 package-level production types. All 27 areas use `graph`.
The root embeds 94 query, 86 mutation and 5 subscription interfaces.
`serviceOperations` reflects on 43 of those interfaces. Set these wiring
references aside. The remaining 49 production types used outside their
owner are below. Each row gives the declaring area and all direct consumers.

| Declared in | Used in | Types |
| --- | --- | --- |
| endpoint | computers | `socketCredential` |
| endpoint | turns | `graphRequest`, `queryExecution`, `queryExecutionKey` |
| access | chat, turns | `chatSession` |
| system | assistant | `AgentModelEntry`, `AgentSettings` |
| system | identity | `ServiceCapabilities` |
| routing | accounts | `Credential` |
| mail | mailbox | `Attachment` |
| mailbox | identity | `CreateMailboxAppPasswordArguments` |
| mailbox | search | `ListMailboxThreadsArguments` |
| contacts | photos | `CircleMember` |
| calendar | mailbox | `SaveCalendarEventArguments` |
| organizer | endpoint | `shoppingEventHub`, `watchedStoreCache` |
| health | contacts | `HealthTypeView`, `ListHealthTypesArguments` |
| location | contacts | `ListLocationVisitsArguments`, `LocationView`, `PlaceVisitView` |
| location | endpoint | `locationEventHub`, `locationRateLimits`, `locationTouches` |
| location | photos | `PlaceView` |
| passwords | endpoint | `afterResponse`, `passwordsDocumentCounts`, `passwordsLimiters` |
| photos | endpoint | `photoSearchMeaningCache` |
| chat | endpoint | `chatCallEventHub`, `chatCallSignals`, `chatRateLimits`, `linkPreviewState` |
| assistant | sources | `AgentView` |
| assistant | system | `UpdateAgentArguments` |
| turns | assistant | `SendAgentFileArguments`, `ShareAgentAttachmentArguments` |
| turns | assistant, computers | `AgentFileUpload` |
| turns | chat | `AgentTurnView`, `AskAgentArguments` |
| turns | chat, connections, feed, memory | `agentOperations` |
| turns | recordings | `voiceSocket` |
| turns | system | `AgentToolView` |
| memory | computers | `RecalledAgentFact`, `RecalledAgentPage` |
| sources | assistant | `AgentCollection`, `GrantAgentSourceArguments` |
| feed | endpoint | `agentFeedEventHub` |
| finance | contacts | `SharedFinanceAccountView` |

The same scan found 187 cross-area function or method names grouped by
declaring area. In particular, `transaction` has 26 other consumers,
`translateError` and `requirePermission` each have 21, `agentWorker` has
13 and `requireAgentPerson` has 11. Before moving a family, list its calls
in both directions and inspect `TypesInfo.Selections` for fields and promoted
methods. Compile all callers to catch implicit interface dependencies.

Tests also reference 14 fixture types across areas. The busiest are
`avatarWorld` (5 other areas), `healthWorld` (4), `calendarShareWorld`
and `chatRelay` (3 each). The others are `financeFixture`, `signInWorld`,
`circleWorld`, `chatWorld`, `queryTransactionDatabase`, `photoWorld`,
`passwordsWorld`, `locationWorld`, `pageShareWorld` and `impersonationWorld`.

## Decision log and import rules

The engineering cleanup plan kept this package together after the Health
pilot. Its median edit rebuild fell from 3.23 s to 0.25 s, but all 25 route
tests stayed in the parent and full test times overlapped. Reopen that
decision with test ownership and measured costs as the first review gate.
Record the result in the cleanup log at implementation time.

- Keep `apigraph.New`, `graph`, the three root interfaces and compile-time
  assertions, HTTP and socket registration, schema construction and worker
  operation factory in the parent. Preserve the order of service checks,
  query transactions and transaction-free mutations, including the calendar
  exceptions. Keep request limits, cancellation, principal checks, audit,
  password response cleanup and subscription shutdown on the same paths.
  Preserve callers of `RemoteImageAddresses`, `TellDueVisitNotices`,
  `TickChatCalls` and `FailChatCallsLeftGoing`.
- The parent imports areas. Embed each area's distinct resolver type by
  pointer and initialize it once per graph. Keep one owner for each cache,
  limiter, event hub and lock. Move that state with its methods. Pass the
  same dependencies to test builders as to production. Check every direct
  `graph` literal so a promoted method never gets a nil receiver.
- Areas import lower packages only. No area imports the parent or another
  area. Extract common access checks, transaction lookup and error translation
  first. Pass narrow interfaces or functions for shared operations such as
  notifications, sharing and worker access. Keep `agentOperations` with
  schema execution and inject its factory. Preserve permission narrowing
  and transaction lifetimes. Avoid a second copy of the whole graph.
- Keep a type with its area unless another needs it. Share just the required
  input and result definitions in lower packages by domain. Use Go aliases
  at existing import paths for reflected interfaces and public types used by
  the CLI, client and tools. Preserve one named definition, fields, tags,
  comments and method signatures. Keep private state private. For example,
  move the location hub into the location resolver and pass the person card
  a narrow read operation. Break the source and assistant dependency in both
  directions by sharing their view and argument types first.
- Keep route tests in each area as external tests that can import the
  assembled endpoint. Move reusable setup into test helpers with explicit
  database, principal and server inputs. Keep helper packages independent
  of the parent where parent tests use them. Internal tests exercise private
  area code directly. Keep full-schema, transport and cross-area assertions
  at the parent. Preserve the original requests, assertions and test names.

## After the Health review

The pilot improved focused checks. It gave no clear full-suite speedup.
Prioritize areas that change often. Move shared contracts before their
consumers. Use a draft per area, pairing only small ones. Compare the schema and
test inventory against each exact base.

- [x] Extract contracts shared across areas.
- [x] Move location with its 82 tests.
- [x] Move computers with its eight tests.
- [x] Move feed with 22 tests. Keep the two settings tests and the
  operations permission test with the parent code they exercise.
- [x] Move recordings with 27 tests.
- [x] Move chat with 57 tests.
- [x] Move link previews with the fetcher, limiter, image route and pruning.
  All 15 tests use the shared avatar fixture and assembled graph.
- [x] Move memory with 30 tests. The nine source operations and the
  paging test spanning both searches moved with sources.
- [x] Move photos with 55 tests. Keep the user deletion and search tests
  with the parent operations they exercise.
- [x] Move sources with 13 tests. The collection test uses the parent service
  configuration. Two cancellation tests cover both GraphQL and MCP routes.
- [x] Move connections with 32 tests. Two operations tests and two document
  checks stay beside the private operations and schema helpers they exercise.
- [x] Move passwords with 60 tests and journal with 15.
- [x] Move turns with 18 tests. Keep three reference checks with the
  finance fixture and three upload tests that exercise the assembled
  chat, feed and project routes in the parent. The agent worker still
  owns each running turn and the lock on its run map.
- [x] Move organizer with 13 tests.
- [x] Move assistant with eight tests. The voice choice, model settings
  and client document checks stay with the assembled graph. The provider
  sign-in lock moves with the functions that acquire and release it.
- [x] Move calendar with 31 tests.
- [x] Move finance with 75 tests, including the three turn reference checks.
  The 20 sharing tests stay with the assembled graph for agent operations,
  person cards and notifications.
- [x] Move system with 15 tests. The two service checks, provider sign-in
  and assistant setup still exercise the assembled graph or parent wiring.
- [x] Move identity with 17 tests. Ten tests of device setup, impersonation
  and session tokens stay with the parent fixtures for mailboxes, sockets,
  agent operations and the assembled graph.
- [x] Move contacts with 65 tests.
- [x] Move mail with 23 tests.
- [x] Move accounts with four tests. Shared picture, measurement and
  deletion tests stay with the assembled graph.
- [x] Move routing with eight tests. Three tests of domain scope, submission
  and schema validation stay with the parent graph.
- [x] Move mailbox with 20 tests. Shared upload tests stay with the parent.
- [x] Move search with the snippet test. The eight cross-area search tests
  stay with the assembled graph.
- [x] Repeat the measurements and report remaining wiring.

With sources, the race-enabled test inventory counted 433 tests in each
API group. The 55 photos tests split 27 and 28. All 866 names matched
the base with their original multiplicities.

Use one file per domain in `internal/api/v1api/contracts`. Keep definitions
only, with aliases at the original import path. The first 18 shared types
need five more field types to preserve their definitions. `AgentView`
uses `AgentSource`, `AgentAllowed` and `AgentBudget`, `AgentModelEntry`
uses `AgentPricing`, and `SharedFinanceAccountView` uses
`SharedCreditUsageView`. Leave the rest with their owners. In particular,
`AgentSettings` can stay with system by keeping the helper called only
from settings there. The model conversion stays outside contracts, as do
`agentOperations` and its factory.

Keep the in-process operations factory in the parent. Inject its method
value into area resolvers that make calls as a person. Voice and recording
use one socket writer per connection. Its lock travels with the writer.

## Original order of work

1. On the untouched base, capture the snapshot and test inventory described
   below. Add an automated comparison before any move. Prove a changed
   description, default or missing operation fails, then revert the probes.
2. Protect descriptions before relocating interfaces. `commentparse` currently
   follows local embedded identifiers within one package. An imported
   interface or alias can lose its methods' comments. Add a cross-package
   fixture and resolve embedded types through their declaring packages,
   including aliases. Regenerate and require identical introspection.
3. Extract the shared access helpers and fixture setup needed for Health.
   Health calls `requirePermission`, `transaction`, `translateError`,
   `requireShareOwner`, `tellAboutShare`, `locationFailure` and `pageOf`.
   Move all 25 tests with it, including the calendar sharing setup they
   use. With the same database, toolchain, machine and warm caches, run
   three alternating trials on each tree. Time a one-line edit, server
   rebuild, Health tests and the entire endpoint subtree. Report ranges,
   medians, largest package and wiring cost. Pause for review if the tests
   still require parent forwarding or the full-suite benefit is unclear.
4. Move journal, organizer and calendar, then contacts and sharing. Follow
   with accounts, identity, routing, mail and mailbox. Extract common
   contracts before the first consumer. Keep service registration central.
5. Move system and assistant settings, sources and memory, then connections,
   computers, turns and feed. Split source methods out of the graph file
   by operation. Preserve the worker callbacks and credential checks.
6. Move chat, recordings, photos and location one owner at a time. Verify
   event delivery, media authorization, socket teardown and periodic work.
   Move finance together initially. Separating budget, credit, estimates,
   net worth and tax by file alone creates 52 argument and result types
   referenced back from the main finance interface. Reassess smaller
   packages after moving the interface groups. Finish passwords and search.
7. Remove temporary adapters when their last caller moves. Retain the public
   aliases needed for compatibility. Update the package map, import tests,
   lint scope and CI groups with each new directory. Repeat the pilot
   measurements and publish the before and after results.

## Checks for every draft

The measured schema has **303 queries, 456 mutations, 7 subscriptions,
772 introspection types and 3 directives**. Counts alone cannot detect a
changed argument. Use the existing `TestSchemaIntrospectionSnapshot` at
the same checkout path on the exact base and candidate. Set `snapshot` to
a different absolute file outside the tree for each run.

    make generate
    TEANODE_SCHEMA_SNAPSHOT_PATH="$snapshot" go test -count=1 \
      -run '^TestSchemaIntrospectionSnapshot$' ./internal/api/v1api/apigraph
    cmp "$baseSnapshot" "$candidateSnapshot"

Use the same script on both revisions. Keep a copy outside the checkout
when the base predates the script. Start in the repository root with two
unused directory paths outside the checkout. Capture the base before
switching to the candidate.

    scripts/compare-apigraph.bash capture "$baseDirectory"
    scripts/compare-apigraph.bash capture "$candidateDirectory"
    scripts/compare-apigraph.bash compare "$baseDirectory" "$candidateDirectory"

The script regenerates comments and saves every test name, including
duplicates across packages. The test writes canonical JSON lines. It does not compare a baseline itself.
Compare every byte including operation names, descriptions, fields, input
defaults, enum values, deprecations, directives and nested list and null
wrappers. Require generated comments and run `TestSchemaBuilds` too.
Never refresh the expected schema in a move. If a separate feature changes
main, rebase and recapture from that base before comparing again.

    go build ./cmd/...
    go test -count=1 ./internal/api/v1api/... ./internal/util/graphapi \
      ./internal/util/commentparse ./internal/client ./internal/cmd/... \
      ./cmd/... ./internal/agent/tools/... ./internal
    make lint-ci

Run with the test database and generated sources. Check client, app,
dashboard and agent documents, parity with CLI and tools, the command
golden, permission refusals, service gates, transaction scope, error text
and subscription behavior. Compare the sorted multiset of test names
across the subtree with the base. Check skipped tests and relative fixture
paths. Compare the sorted package list from all six
non-vector jobs against `go list -mod=vendor ./cmd/... ./internal/...`.
Concatenate the two API jobs' race-enabled test inventories and compare
the sorted names, keeping duplicates, with the full subtree inventory.
Extend the error-text check to the subtree and move sleep
inventory paths with tests. On a mismatch, stop that move, isolate the
difference and revert or split the offending step before proceeding.

## Health pilot

The ten Health operations now use an embedded resolver. All 25 route tests
live in the external test package beside it. They construct the endpoint,
use its router and call the same agent operations factory as the worker.
Other areas still use the parent sharing fixture. Health needs no parent
test forwarding. The generated schema and the sorted multiset of 866 test
names matched the base byte for byte.

The largest package fell from 72,993 to 71,424 production lines. Health has
1,489 lines and shared access has 205. Registration takes three lines in
the parent (import, embedding and initialization). The resolver declaration
takes four lines. A 34-line file keeps 27 type aliases. Six existing helper
bodies now delegate to shared functions. The agent factory adds 11 lines
including imports. Across all affected packages the net cost is 125
production lines and 162 test and fixture lines, counting comments and blanks.

We timed alternating before and after runs at the same path on eight
processors with Go 1.26.12, warm caches, generated comments and a local
test database. Each trial appends a distinct comment to `health.go` or
the unchanged `journal.go`, builds the server, runs the same 25 Health
or 15 journal tests by name, then runs the full endpoint subtree.
Tests use `-count=1 -v`. Restore the file between runs. Times are wall
seconds for each command. We did not trace whether the server linked
in these pilot runs. Exclude warm-ups and interrupted runs.
The timing base was the comparison branch. Its endpoint sources
matched main when the comparison merged.

| Edit | Measurement | Tree | Trial 1 | Trial 2 | Trial 3 | Range | Median |
| --- | --- | --- | ---: | ---: | ---: | ---: | ---: |
| Health | Comment build | Before | 8.613 | 11.432 | 7.471 | 7.471 to 11.432 | 8.613 |
| Health | Comment build | After | 3.759 | 3.430 | 3.249 | 3.249 to 3.759 | 3.430 |
| Health | Area tests | Before | 13.149 | 16.736 | 14.128 | 13.149 to 16.736 | 14.128 |
| Health | Area tests | After | 4.574 | 4.533 | 3.824 | 3.824 to 4.574 | 4.533 |
| Health | Full suite | Before | 97.926 | 110.790 | 92.007 | 92.007 to 110.790 | 97.926 |
| Health | Full suite | After | 115.118 | 99.683 | 94.298 | 94.298 to 115.118 | 99.683 |
| Journal | Comment build | Before | 7.363 | 7.736 | 8.726 | 7.363 to 8.726 | 7.736 |
| Journal | Comment build | After | 8.238 | 7.409 | 7.276 | 7.276 to 8.238 | 7.409 |
| Journal | Area tests | Before | 11.575 | 13.116 | 13.341 | 11.575 to 13.341 | 13.116 |
| Journal | Area tests | After | 14.251 | 12.292 | 12.395 | 12.292 to 14.251 | 12.395 |
| Journal | Full suite | Before | 95.702 | 94.379 | 99.856 | 94.379 to 99.856 | 95.702 |
| Journal | Full suite | After | 101.054 | 92.743 | 102.937 | 92.743 to 102.937 | 101.054 |

After a Health comment edit, the build command and focused tests finished sooner.
Journal and full-suite ranges overlap. These trials show no clear
full-suite speedup. The review approved moving the remaining areas.

## Balancing the server jobs

The three most recent successful main CI runs when we started were on
`86a7601d5`, `30a03706c` and `d4b178c52`. For each run, sum the seconds in
the Go package results by job, then repeat with the new assignments.
For a resolver package, add both old halves to its new job. The table
shows the median of each set of three totals, rounded to seconds. The
last column uses the elapsed time of the original CI Test step, including
compilation. Packages run concurrently, so the sums measure work, not
elapsed time.

| Job | Previous package seconds | Reassigned package seconds | Previous Test step (s) |
| --- | ---: | ---: | ---: |
| agent | 185 | 185 | 228 |
| database | 315 | 315 | 338 |
| api-1 | 257 | 407 | 205 |
| api-2 | 434 | 398 | 282 |
| commands | 65 | 410 | 83 |
| rest | 759 | 419 | 355 |

The largest estimated load stayed in rest and fell from 759 to 419
package seconds. The slowest original Test step was rest at 355 seconds.
The vector jobs for agent and database stay separate and unchanged.

The first split put the parent, passwords, chat, contacts and photos in
api-1 and all other resolver packages in api-2. This separates
passwords and location and avoids building the whole API twice just to
list names. The commands job took computer, photo and the agent tools
tree. Computer, passwords and location start first in their respective
jobs. New packages enter the group for their tree or fall through to rest.

### Final CI adjustment

Three green main runs with whole packages gave these Test step times in
seconds. The three commit columns are individual runs. The vector variants
still repeat agent and database separately.

| Job | `c35b07cc4` | `c1cfae0e1` | `543ad235f` | Median |
| --- | ---: | ---: | ---: | ---: |
| agent | 217 | 229 | 224 | 224 |
| database | 307 | 270 | 276 | 276 |
| api-1 | 176 | 172 | 208 | 176 |
| api-2 | 204 | 173 | 213 | 204 |
| commands | 211 | 287 | 240 | 240 |
| rest | 139 | 173 | 206 | 173 |

Among the jobs that share packages, commands took 67 seconds longer than
rest at the median. Move only `internal/photo` from commands to rest and
start it first there. It took 26, 40 and 36 seconds in those runs. The
API package `apigraph/photos` stays in api-1. Package times overlap, so
moving a 36-second package need not save 36 seconds. The database job
had the longest median Test step overall and runs a single package.

One repeat on the same eight-processor machine timed the two affected
jobs separately, including package selection. We warmed the race build cache
first and ran each group with `go test -mod=vendor -race -count=1 -timeout 30m`
and the vector extension off. These times compare the two assignments on
that machine only.

| Test step | Before (s) | After (s) |
| --- | ---: | ---: |
| commands | 76 | 63 |
| rest | 54 | 57 |

The longer step fell by 13 seconds. Rest got three seconds slower.
This single pair does not establish a speedup for the whole CI run.

## Final comparison

- [x] Measure the parent of the Health move (`b3ab2cf79`).
- [x] Repeat after Mailbox and Search on `543ad235f`.

The largest production package fell from 72,993 lines in `apigraph` to
7,482 in `finance`. The parent has 5,024 production lines. Its test files
went from 51,314 lines to 9,443. These are physical Go lines per directory,
including comments and blanks. The parent retains 144 of the 869 tests.

The original inventory counted the endpoint and access alongside 25 feature
areas. Link previews now have their own resolver because the fetcher,
limiter, image route and pruning state belong together. That gives 26 area
packages. All GraphQL operations live in those packages. The only exported
method declared directly on `graph` is `AddRoutes`.

Keep request execution, schema assembly, principal resolution, shared
permission and service checks, transaction boundaries, request limits,
socket handling and the agent operations factory in the parent. An area
can call another through an injected function without importing it.
Whole-schema, transport and cross-area tests exercise the assembled graph.

### Wiring

Before Health there were no area registrations. The final tree has three
kinds of wiring.

- `apigraph.go` uses 78 lines for 26 imports, 26 embedded pointers and
  26 initializations. Three are direct assignments and 23 call helpers.
- The 26 parent area files plus `contracts.go` total 2,486 lines, including
  402 lines in the 23 initialization helpers. The files also keep aliases,
  callbacks and shared helpers. This total is part of the parent count.
- The 26 exported resolver struct declarations total 456 lines in their
  area packages. Count each from the type declaration through its closing
  brace, including fields, comments and blank lines.

### Timed trials

Use eight processors, Go 1.26.12, PostgreSQL 17, generated comments and
warm caches. Run `make generate` first. Take the 25 Health and 15 Journal
test names from the respective area test files and use the same two exact
name lists on both trees. Before the split, both source files and both
test selections are in the parent. Afterwards use the corresponding
`health` and `journal` subdirectories. In each round run Health first, then
Journal. Discard one warm-up round for each edit kind on each tree.
Time each command separately and restore the original bytes before the
next edit. Run the last command only for the comment trials.

    root=./internal/api/v1api/apigraph
    # Set package to the parent before the move and the area afterwards.
    # Set names to the area test names joined with a vertical bar.
    go build ./cmd/teanode-server
    go test -count=1 -v -run "^($names)$" "$package"
    go test -count=1 -v "$root/..."

Report wall seconds and take the middle of three trials for each median.

#### Comment edits

Append a different one-line comment at the end of the file. The original
runs used separate machines of the same size with the same software.
In a separate warm-cache check with `go build -x ./cmd/teanode-server`,
each comment compiled only the edited package on both trees. No importer
compiled, the linker never ran and the server binary stayed byte for byte
identical. These build times measure how quickly Go can reuse that binary.

All six full runs on each tree completed without skips.
The three additional tests on the final tree
cover mailbox grants for agent commands and search, and error reporting
for malformed mail. All 866 earlier names remain.

Comparing all 779 schema rows across the two revisions found two changed
descriptions. The separate watch feature in `e5790f1fe` updated
`WatchCodingTeam` and its `changeUrl` argument to describe watching a
build. No other schema value changed.

| Edited file | Measurement | Tree | Trial 1 | Trial 2 | Trial 3 | Median |
| --- | --- | --- | ---: | ---: | ---: | ---: |
| `health.go` | Comment build | Before | 3.898 | 3.598 | 3.224 | 3.598 |
| `health.go` | Comment build | After | 0.295 | 0.324 | 0.304 | 0.304 |
| `health.go` | Area tests | Before | 11.327 | 10.903 | 10.294 | 10.903 |
| `health.go` | Area tests | After | 3.327 | 5.018 | 3.467 | 3.467 |
| `health.go` | Full suite | Before | 79.565 | 65.152 | 67.443 | 67.443 |
| `health.go` | Full suite | After | 53.941 | 52.741 | 52.796 | 52.796 |
| `journal.go` | Comment build | Before | 4.090 | 3.054 | 3.442 | 3.442 |
| `journal.go` | Comment build | After | 0.322 | 0.336 | 0.305 | 0.322 |
| `journal.go` | Area tests | Before | 12.149 | 9.683 | 9.733 | 9.733 |
| `journal.go` | Area tests | After | 2.460 | 2.827 | 2.644 | 2.644 |
| `journal.go` | Full suite | Before | 102.003 | 64.638 | 66.730 | 66.730 |
| `journal.go` | Full suite | After | 51.117 | 56.221 | 49.380 | 51.117 |

The full suite still runs every area. After a comment edit its median
fell from about 67 seconds to 53 for Health and 51 for Journal.

#### Edits that change the binary

Use one machine for both trees. Add a distinct `trial` tag to the existing
struct tag on `HealthPeriodView.StartDay` or `ListJournalDaysArguments.FromDay`.
`journal.go` has no function bodies, so we used type edits in both files.
This changes exported type information without changing the JSON or GraphQL
tags. Check that each binary contains its trial string and has a new hash.

Separate `go build -x` runs showed one link per tag edit on both trees.
Before the split Go compiled `apigraph`, `apimail`, `v1api` and `server`.
Afterwards it compiled the edited area and those same four packages.
We timed ordinary builds without tracing.

| Edited file | Measurement | Tree | Trial 1 | Trial 2 | Trial 3 | Median |
| --- | --- | --- | ---: | ---: | ---: | ---: |
| `health.go` | Rebuild and link | Before | 7.474 | 6.707 | 6.819 | 6.819 |
| `health.go` | Rebuild and link | After | 5.176 | 5.118 | 5.067 | 5.118 |
| `health.go` | Area tests | Before | 9.836 | 9.356 | 9.934 | 9.836 |
| `health.go` | Area tests | After | 4.115 | 3.571 | 3.654 | 3.654 |
| `journal.go` | Rebuild and link | Before | 7.268 | 6.932 | 7.069 | 7.069 |
| `journal.go` | Rebuild and link | After | 5.038 | 5.232 | 5.669 | 5.232 |
| `journal.go` | Area tests | Before | 9.705 | 8.777 | 9.411 | 9.411 |
| `journal.go` | Area tests | After | 3.513 | 3.521 | 3.451 | 3.513 |

With a link, Health builds took 1.701 seconds less (25%) and Journal
builds took 1.837 seconds less (26%). The 0.304 and 0.322 second comment
builds skip that work. Focused tests improved more, by about 63% for
both areas. These trials measure changes to exported types. We did not
time full tests for tag edits, clean builds, shared check edits or request
latency.
