# Pay the engineering debt

This ExecPlan is a living document. `Progress`, `Surprises & Discoveries`,
`Decision Log` and `Outcomes & Retrospective` are kept up to date as work goes
on. It is self-contained: it assumes only this repository.

## Purpose / Big Picture

Nothing here changes what TeaNode does. It makes the next change cheaper: the
server's tests answer in minutes, a package has one job and may only import
what is below it, and the checks we keep are the ones that find something.

Four rules hold for every step:

- **One owner for each decision.** A package that got a second job is split,
  and the old way is removed in the same pull request.
- **A rule is a test.** A boundary that only a document states is crossed again.
- **A check proves it can fail.** Each new check is first run on a deliberate
  mistake. A skipped test is not a passed one.
- **Less work before more machines.** Tests are made to do less, then shared
  out. No test, assertion or check is dropped for speed.

## Where things stand (2026-12-28)

- `internal/agent` has 77,000 lines and one type with 759 methods.
  `internal/api/v1api/apigraph` has 72,000, `internal/db` 70,000,
  `internal/cmd` 48,000.
- Imports that point the wrong way: `internal/db` imports `finance`,
  `calendar`, `health` and `agent/privateturn`; `internal/config` imports
  `internal/db`; the client program's `internal/cmd` imports `internal/db`,
  `internal/llm`, `internal/api` and `internal/search`; 18 packages below
  `internal/agent/tools` import `internal/client`.
- The server job of CI takes about 25 minutes, most of it one `go test -race`
  over everything on one runner. `apigraph`, `agent`, `db` and `cmd` take
  almost all of it. About 5 percent of the tests in `agent` and `db` run in
  parallel. At the first count, 95 test files slept.
- The "Vector database" job runs all of `db` and `agent` a second time.
- `.gogolint.yaml` has 159 lines, among them struct tags nothing uses, two
  rules that are switched on with nothing to do or off, and a target that does
  not exist. `packageLog` makes 23 packages declare a logger they do not use.
- `.golangci.yml` configures two linters that do not run, and 12 `nolint`
  comments name linters that do not run.
- 17 functions are longer than 300 lines; the longest is a turn of the agent,
  with 721.
- 22 exported functions are never used, and 35 only by tests.

## Milestones

Each is one or a few pull requests, merged on its own. The order is by what
makes the later ones cheaper.

### 1. Tests that answer quickly

1. Split the server job by package group onto several runners: `agent`, `db`,
   `apigraph`, `cmd`, and the rest, with formatting and lint in a job of their
   own. A test checks that every package is in exactly one group, so that a new
   package cannot be left out.
2. The runs of `agent` and `db` against a database with the vector extension
   become two of those groups.
3. Turn off the durability of the test database (`fsync`,
   `synchronous_commit`, `full_page_writes`) in CI and in `make test`, and
   check that it is off.
4. Take the slowest 30 tests from a recorded run and make each do less: smaller
   fixtures, a cheap password hash, one shared setup.
5. `t.Parallel()` in `agent`, `db` and `apigraph` where a test has a database
   of its own, a package at a time.
6. Replace sleeps with a clock that is handed in, `testing/synctest`, or the
   event itself. A check holds the list of files that still sleep; it may only
   get shorter.

Acceptance: the same tests run, by count, as before; the server's checks are
done in under 10 minutes.

### 2. Checks that earn their place

1. `.gogolint.yaml` holds only what differs from the defaults, each exception
   with a reason that is still true. Fix code before adding one. Remove the
   loggers nobody uses. `make check-naming` first runs on a file with one
   mistake for each rule.
2. `.golangci.yml` loses its dead blocks; `nolint` comments for linters that do
   not run go; `nolintlint` keeps it so.
3. Delete exports nobody uses, and those only tests use, with their tests. A
   check fails on a new one.
4. Compatibility code without a date of removal gets one, or goes.
5. The dashboard's CSS has a linter (Stylelint) beside eslint: unknown and
   duplicate properties, colors only from `web/src/tokens.css`, no `!important`,
   and classes nothing uses.
6. The rules of `CONTRIBUTING.md` that only review checks today get a check, each
   with a list of today's exceptions that may only get shorter: package variables
   that change, fields set from outside the package that keeps them, American
   spelling, and links between documents that lead nowhere.

Acceptance: `make lint-ci` and `make lint` pass with no finding hidden by a
limit.

### 3. Imports that point one way

A test, `internal/imports_test.go`, states the rules and lists today's
exceptions; the list may only get shorter.

1. `models` and the packages below `util` import nothing above them. `db`
   imports only `models`, `util` and its migrations: the arithmetic it borrows
   from `finance`, `calendar` and `health` moves to its callers or to a small
   package both use.
2. `config` no longer reads its own database: the store is handed in where the
   server starts.
3. The client program reaches a running server only through `internal/client`.
   Shared local database openers belong to `internal/configstore`; server
   commands call them there. The client keeps narrow reads in
   `internal/localserver`: its local profile mints a loopback token,
   `teanode dkim show` works before the server starts, and
   `teanode hook install` detects the local server. Those first-run commands
   and their names remain available. `internal/cmd` and `internal/client`
   import no `db`, `configstore` or `bootstrap`.
4. Agent tools use `tools.Operations` for the person's calls, with its
   `Execute` and `Permissions` methods. Packages that need only `Execute`
   use `client.Executor`. The tools keep shared API documents, result types
   and formatting from `internal/client`; moving these would add wrappers
   without removing a dependency. An import guard rejects concrete
   `client.Client` and `client.New` use in tool packages.

### 4. Packages with one job

Out of `internal/agent`, one at a time, each with its state and its tests, by
script and with no change in behavior: the background memory runs, ingest,
recordings, the coding team, finance, budget, operator checks and journal
writing. The agent keeps the turn. A
package takes exactly what it needs in its constructor, returns its own type,
and never the whole agent. `apigraph` and `db` stay in their current packages;
a move needs evidence that it reduces work or reader load. The turn itself is
kept in `internal/agent/ask.go`: its budget, compaction, steering, model,
tool and restart paths share state and save order across the proposed steps.
Revisit it when a tested boundary reduces that shared state or measured work.

Before each move, the open pull requests that touch the same files are merged.

### 5. Documentation

`docs/reference/project-structure.md` names every package, and a test compares
the two. The rules above go into `CONTRIBUTING.md` as one table: what you
change, the rule, and what checks it.

## Validation

For every step: `make lint-ci`, the full test suite, and the number of tests
before and after. For moves also the merged tree is built and tested, and the
server is deployed and looked at, since a move breaks what no test covers.

## Progress

- [x] Studied and measured.
- [x] Milestone 1.
  - [x] Steps 1 to 3: groups side by side, and a test database that skips the
    disk.
  - [x] Steps 4 and 5: every test that shares nothing runs beside others, a
    cheap password hash in tests, and the slowest tests do less. `agent`,
    `db`, `apigraph` and `cmd` took 2,611 seconds one after another on one
    8 processor machine, and take 817 with the same 3,348 tests.
  - [x] Step 6: sleeps. The check records exact call counts, refuses increases
    against the base branch, and requires a reason for every remaining file.
    Event waits and database lock observation replace the waits that cost time
    or depended on machine speed. Real-time assertions and short polls with
    deadlines remain. The list is 106 calls in 75 files, down from 151 calls
    in 86 files at the recount.
- [x] Milestone 2.
  - [x] Both linter configurations hold only what has an effect, `make
    check-naming` first proves that each rule can fail, and the exceptions for
    linters that never ran are gone.
  - [x] Every goroutine has a panic guard (`recover`, 111), and the loops that
    run as long as the server guard each step.
  - [x] The other findings, a rule at a time. The initial 4,470 were: `errorprefix` 1,926,
    `naming` 1,482, `deferunlock` 599, `abbreviation` 241, `recover` 111,
    `singleletter` 110, `receiver` 1.
  - [x] (2026-12-29) The `receiver` finding is gone: `tokenKindAndCount` names its
    receiver `self`. The other rules were handled in later pull requests. The
    generated GraphQL schema is unchanged, `make lint-ci` reports 0 issues,
    and all 6,282 declared Go tests remain in place. The merged tree's test
    runs report 0 failures.
  - [x] (2026-12-29) The 241 `abbreviation` findings are gone after Go-aware
    renames. The generated GraphQL schema is identical, and all 6,283 declared
    Go tests remain. `make lint-ci` reports 0 issues. The full Go test runs
    report 7,198 and 260 named results with 0 failures; 50 tests requiring
    optional services or tools were skipped.
  - [x] (2026-12-29) The 110 `singleletter` findings are gone after Go-aware
    renames. JSON names and tags and the generated GraphQL schema are unchanged.
    All 6,283 declared Go tests remain, and `make lint-ci` reports 0 issues.
    The full Go test runs report 7,198 and 260 named results with 0 failures;
    33 tests requiring optional services or tools were skipped.
  - [x] The `errorprefix` trial prefixes errors made by `internal/computer`.
    Its relay, scan and command output keeps the same text, including
    the missing-hashes reply understood by older servers.
  - [x] The server and computer locks were moved into short scopes in
    [the server locking change](https://github.com/ziyan/teanode/pull/942).
    Three releases remain manual because another function hands them the lock.
    [The remaining locking batch](https://github.com/ziyan/teanode/pull/978)
    cleared 264 findings in its trial. Two later `internal/agent` sites now
    release by defer in helpers, leaving work after the release outside the lock.
  - [x] The final unit-name batch cleared 268 naming findings, including
    `recordingPCMBytesPerMS`, with Go-aware renames. The five findings added
    after the inventory are also fixed. [The final batch](https://github.com/ziyan/teanode/pull/1054)
    leaves zero gogolint findings; `make lint` passes, and the generated
    GraphQL schema and all 75 tool definitions are unchanged.
- [x] Milestone 3.
  - [x] `internal/imports_test.go` checks the allowed imports, rejects new
    exceptions and reports obsolete ones.
  - [x] Step 1. Move build information, Health types and periods, and calendar
    redaction into packages shared with `db`.
  - [x] Step 1. The database shares finance records, errors, calculations
    and provider rules through `internal/models/finance`. It now imports only
    models, utilities and its migrations within the project.
  - [x] Step 2. Server startup and local commands open the database store in
    `internal/configstore`. The configuration package has no database import.
  - [x] Step 3. `internal/configstore` owns local database openers; server
    commands call them, and the client uses narrow local reads for its
    existing first-run console and otherwise calls the server through
    `internal/client`.
  - [x] Step 4. Tool packages already call through `tools.Operations` or the
    `Execute`-only `client.Executor`. An import guard rejects concrete client
    construction and types; shared documents and result types stay in client.
- [x] Milestone 4.
  - [x] Move requested and nightly journal writing, refresh, evening questions
    and location journals to `internal/journaljobs`.
  - [x] Move conversation filing and its sweep to `internal/memoryjobs`.
  - [x] Move dream scheduling, budgets, reading and graph maintenance to
    the same package. The agent handles model permissions and domain callbacks.
  - [x] Move budget projections, savings, candidate rules and their tests to
    `internal/budget`. The agent handles rate updates, mutes and queueing.
  - [x] Move the coding team and its tests to `internal/codingteam`. The agent
    supplies the computers, feed, notifications and shutdown lifetime.
  - [x] Move bank sync, spending categories, statements, receipts and tax documents
    to `internal/financejobs`. The agent checks budgets and records model usage.
  - [x] Move recording jobs to `internal/recordingjobs`. The agent keeps
    dream evidence checks, tool restrictions and the original job lifecycle.
  - [x] Move knowledge source readers and page checkpoints to `internal/ingest`.
    The agent schedules jobs, assigns computer turns and supplies model calls.
  - [x] Keep `apigraph` in one package after a Health split pilot. On the same
    eight-processor box, three runs gave median rebuilds after editing Health
    of 3.23 seconds before and 0.25 seconds after; the 25 Health route tests
    stayed in the parent package (3.87 and 3.58 seconds), and whole-package
    test times overlapped (59.24 to 78.63 seconds before, 58.43 to 76.31 after).
    The split also needed 19 lines of resolver wiring. Revisit it only when an
    area owns its route tests without forwarding through the parent and a
    repeatable whole-package benefit outweighs that wiring. Keep `db` together
    under the same test: its size alone does not justify a split.
  - [x] Keep the turn in `ask.go`. Its steps cross the budget, compaction,
    steering and restart boundaries; moving methods into step files would
    leave the same state and ordering to understand across more files.
  - [x] Move provider price checks and storage samples to `internal/operatorjobs`.
    The agent delivers operator messages and waits for work at shutdown.
- [x] Milestone 5. `TestProjectStructure` checks the Go package list in both
  directions. The table in `CONTRIBUTING.md` names the check for each rule
  and says which parts need review.

## Surprises & Discoveries

- Tests already copy a migrated template database, so the time is in the tests
  and in running them on one machine, not in migrations.

- The tests wait far more than they compute: while they ran one at a time, the
  machine was 70 to 90 percent idle, waiting for answers from the database.
- One test of 1,440 deliveries of the same day's visits was a third of the
  API's time. It keeps every order, and has a database for each first event.
- A password's hash takes seconds under the race detector, and so does the key
  of a passphrase. Tests hash cheaply (`security.HashPasswordsCheaplyInTests`,
  which panics outside a test) and derive each key once.

- golangci-lint rejects its own configuration here: two blocks sat where version
  2 does not read them, so they never did anything. `golangci-lint config
  verify` says so.
- Eight of the 22 acronyms, all the compound words, and the settings of four
  rules in `.gogolint.yaml` repeated the defaults or did nothing.

- A guard around a goroutine is not enough by itself. Where somebody waits for
  its outcome, a recovered panic leaves them waiting, or leaves an empty answer
  that reads as a real one; `deferutil.Protect` answers it as an error. Around a
  loop it ends the loop: outgoing mail and the messages between instances would
  have stopped until the next restart. And a lock released without `defer` stays
  held. The locking changes above cleared the historical `deferunlock` count.
- `internal/util/periodic` ended the process when a run panicked.
- On a small build box, the default temporary filesystem filled while the
  pinned linter checked every package. An on-disk temporary directory lets the
  check complete without changing the code or its checks. The test suite also
  needs a short temporary path for Unix sockets and a PDF text extractor for
  its document tests.
- GraphQL introspection lists types in a variable order. Sort the lists before
  comparing schema fingerprints; the receiver rename then yields the same
  fingerprint on both sides.
- The schema's comment reader omits descriptions when the baseline runs from
  a second clone. Comparing both versions at the same path retains the full
  schema and yields identical fingerprints after the abbreviation renames.
- The server recognizes a computer's missing-hashes reply by its wire text.
  The computer must keep that reply unchanged when its internal error gains a
  package prefix.

## Decision Log

- Close the [endpoint split](apigraph-packages-execplan.md#final-comparison)
  with 26 resolver packages. Keep request execution, shared checks and
  cross-area wiring together in the parent. The package map lists the
  owner of each area.

- Continue the [endpoint split](apigraph-packages-execplan.md#after-the-health-review)
  for frequently changed areas after reviewing the Health trials. Share
  only types needed across areas. Compare the complete schema and test
  inventory for each group, and repeat the timings at the end.

- Revisit the endpoint split with [one Health pilot](apigraph-packages-execplan.md).
  Move all 25 route tests with the resolver. Require an identical generated
  schema and test inventory. Review three trials and the extra wiring before
  deciding whether to move another area.

- Split the [client commands by area](cli-packages-execplan.md). Each area
  can own its commands and tests, and a single ordered list already assembles
  them. Keep shared helpers below the areas. The database decision stands.
- Do the Milestone 4 package moves before Milestone 3 steps 3 and 4, then
  give each step its own pull request. Moving work out of the agent first
  reduces the number of tool dependencies to untangle. At the decision,
  27 production files in 18 tool packages imported `internal/client` and
  16 of those files referenced 55 client types. Recount after the moves.
  The client program still opens the database for local sign-in, hook
  installation and offline `dkim show`.
- Keep those three local client behaviors. `internal/configstore` owns the
  shared local database openers; `internal/localserver` exposes only the two
  reads the client needs. The import guard names both packages and their reasons.
- Tool packages use narrow call interfaces already. Moving shared API documents
  and result types out of `internal/client` would add indirection without
  changing what the tools depend on, so step 4 guards against concrete client
  use instead of rewriting the tools.
- A test stays serial when it, or a helper it calls, sets the environment, the
  working folder or a package variable, or bounds the time something takes.
  The 457 that do run first, by themselves.
- `packageLog` is off: it made packages that log nothing declare a logger.

- Tests first: every later milestone runs them many times.
- `agent` and `db` still run with and without the vector extension: a search
  takes another path with it, and no list says which tests that touches. Side
  by side the second run costs no waiting.
- The API tests are one package and the slowest, so they are two groups, every
  other test each.
- The groups need no test of their own: the last one is every package the
  others do not name.
- No limit on lines per file or function. Size shows where to look; the reason
  to split is a second job.
- Rename the lone receiver through Go symbol resolution. It changes only the
  method's local identifier and leaves every external name unchanged.
- Keep `NetConn` as the name of the external connection wrapper method. The
  interface must use that exact name to unwrap a TLS connection, so the
  abbreviation rule allows that one name.
- At an output edge, replace each wrapped cause's last occurrence with its
  display text, then remove one leading package prefix. Keep prefixes in logs.

## Outcomes & Retrospective

To be written.
