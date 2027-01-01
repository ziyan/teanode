# Contributing to TeaNode

TeaNode is a mail server. Mail is unforgiving: a mistake does not throw an
exception, it silently loses somebody's message or gets a domain's reputation
burned. That shapes most of what follows.

Start with `docs/reference/local-development.md` to get a build and a database.

## Where each rule is

Use the last column to find the check to run. Named tests cover specific cases.
Where a rule needs human judgment, the table says **review**.

| What you change | The rule | What checks it |
| --- | --- | --- |
| [A feature](#building-a-feature) | Ship the same GraphQL operation on the dashboard, in tools, on the command line and in both apps in one pull request. | Command and tool parity tests such as `TestGoalParity` in `internal/cmd`, review of all five surfaces |
| [A contract](#one-current-contract) | Move callers together. Give compatibility code for released apps a removal date. | review |
| Client commands, flags or help | For deliberate changes run `go test ./cmd/teanode -run '^TestCommandTree$' -update` and review the diff. Never update it for a package move. | `TestCommandTree` in `cmd/teanode` |
| A Go package | Add, move or remove its row in the [package list](docs/reference/project-structure.md). | `TestProjectStructure` in `internal` |
| Imports | Follow the [allowed import directions](internal/imports_test.go). Remove obsolete exceptions. | `TestImportDirections` in `internal` |
| [Package boundaries](#package-boundaries) | Give each decision one owner. Only the package that owns a type may change its state. Explain mutable package variables beside the declaration. | review |
| Exports and callers | Remove unused code and keep names private to their package where possible. | `make lint-ci` for unused private code, review for exports |
| [Shared work](#any-instance-can-take-the-next-request) | Persist progress and claim jobs in the database. A replaced worker cannot finish the new claim. | `TestOldJobClaimCannotFinishAReplacement` in `internal/db`, review of recovery |
| [Permissions](#permissions) | Enforce access on the server. Test a permitted and a refused call. | API tests such as `TestACallerWithoutThePermissionSeesNotFound` in `apigraph`, review |
| [Storage](#storage) | Put searchable records in PostgreSQL and file contents in the blob store. | review |
| [Migrations](docs/coding/database-migrations.md) | Pair each migration with its `.reverse.sql` and test the data after rollback. | `make test` loads both files and runs `TestMigrate`, review of rollback coverage |
| [Settings and defaults](#a-constant-is-an-alarm) | Document configuration fields in [Configuration](docs/configuration.md). Explain fixed limits. | `make check-config-docs` for fields, review of defaults and limits |
| [Server invariants](#invariants) | Keep identifiers and the server secret stable. Leave disabled integrations idle and serve ACME challenges before authentication. | review |
| Go formatting and lint exceptions | Run gofmt and remove ineffective `nolint` directives. | `make check`, `make lint-ci` |
| [Go names](#naming), receivers and struct tags | Follow the acronym and abbreviation rules, use `self` and spell tags consistently. | `make check-naming` with gogolint installed |
| Locks and goroutines | Defer unlock and start goroutines with `defer deferutil.Recover()`. | `make check-naming` with gogolint installed |
| [Comments](#comments) and terminology | Explain decisions, document exports and use consistent American English. | review |
| [Errors](#errors) | Mark internal errors with the package name and strip it from text for people. | `make check-errorprefix-marked`, `make check-error-text-clean` for the packages it lists, review elsewhere |
| [Agent tools and prompts](#the-agent) | Enforce limits at the call site. Try prompt changes on a real model. | review of limits and [evaluation results](docs/evaluation/), `TestDraftPromptGolden` for the draft prompt |
| [Dashboard](#the-dashboard) | Match the English catalog, explain link-style buttons and validate queries against a running server. | `make check-catalogs`, `make check-link-buttons`, `make check-queries` |
| Dashboard CSS | Use palette tokens. Remove unused classes, `!important`, duplicate properties and ID selectors. | `make lint-css` |
| [iPhone buttons and rows](#the-iphone-app) | Match symbol and text colors, align row symbols and give a tap one action. | `make check-button-colors`, `make check-row-symbols`, `make check-row-taps` |
| iPhone navigation | Attach sheets outside lists and menus, use inline titles for title menus and hide the tab bar under a screen's own bottom bar. | `make check-presentations`, `make check-title-menus`, `make check-tab-bars` |
| [Mobile screens](#the-android-app) | Ship the server first. Supply demos in both apps and inspect the pictures. | iOS screenshot jobs, Android `:app:testDebugUnitTest`, review |
| [Tests](#tests) | Run independent tests in parallel. Keep unit tests off the network and new Go tests free of sleeps. | `make check-test-sleeps` for files calling `time.Sleep`, review of isolation and behavior |
| Examples and credentials | Invent all examples and keep private data and secrets out of the repository. | `make check-secrets`, Gitleaks, review |
| [Changelog](#changelog) | Describe user-visible changes or label internal work `no changelog`. | `.github/scripts/check-pr-changelog.sh` for entries, review of exemptions |
| [Team coordination](docs/team/agent-team.md), [decisions](#decisions) and documentation links | Coordinate overlapping changes, record exceptions and check links. | review |

If rules disagree, raise both before choosing. Change a rule through a
[decision record](docs/decisions/README.md), link it from the decision it
replaces and update this guide in the same pull request. See also
[lessons learned](docs/coding/lessons-learned.md).

## Before you send a change

    make format        # gofmt
    make lint
    make test          # starts a PostgreSQL container automatically
    make build

Merge only on green checks, and only after looking at what they made: for a
change to a screen, the CI screenshots or a running server. A branch that
another open pull request is based on keeps its branch when it merges, or
GitHub closes the one stacked on it.

For an `ios/` change, add one pull request line such as `Screens: finance-accounts, coding-*` or `Screens: all` to name extra screenshot pages.
A new `shoot` line in the iOS workflow also needs a row in `ios/scripts/screenshot-durations.csv`; leave its times empty until measured.

Run `make lint-ci` to reproduce the server lint job. `make lint` also runs
Stylelint and the local naming check, which skips if gogolint is absent.

## Building a feature

A feature is done when all of these hold, not when the code compiles.

- **Plan a large one first.** A feature that adds tables, a subsystem or a
  new surface starts as a plan under `docs/planning/` (`<name>-execplan.md`,
  shaped like its neighbors): the tables it adds, field by field, the
  operations and tools, the screens, what is left out, and the decisions
  somebody had to make. Settle the names there, because renaming after the
  code exists touches every surface. The plan is then built whole, in one
  pull request, rather than as a trail of halves.
- **Coordinate with what is in flight.** Before starting, read the open pull
  requests and the plans under `docs/planning/` for work on the same tables,
  files or screens. Build on it or settle an order instead of colliding.
  Rebase onto `main` before opening, and renumber a migration if `main` took
  its number meanwhile.
- **Keep all five surfaces in step.** Use the same fields, names and
  refusals everywhere. If a surface must wait, explain why in the pull
  request and open the follow-up before merging.
- **Follow the closest existing feature.** Copy the shape of its tables,
  operations, job, tool entries and pages, and reuse the words it already
  uses for the same idea. A new word for an old idea, or a convention no
  neighbor uses, needs a reason in the pull request.
- **Use it for real.** Run it against a server with a model configured and
  do what a person would: send the message, attach the file, ask the agent
  to do the thing its new tool exists for, on the phone as well as the
  desktop. Most of what a review would miss shows up in the first real use,
  and `docs/evaluation/end-to-end-tasks.md` is where a task worth repeating
  is written down.
- **Look at it.** Walk every screen the change touches on a running server, at
  desktop and phone widths, in light and dark, from real screenshots: spacing,
  alignment, rows that cannot be told apart, text that overflows, a way back.
  Fix what you find before asking for review.
- **Review it, then fix what the review finds.** Read the whole diff as a
  reviewer would, or have one read it, and fix every finding before calling it
  done; a finding left open says why in the pull request. Then review again:
  fixes bring their own findings, and a change is ready when a round finds
  nothing.

## Architecture

### One current contract

Remove old routes, aliases, formats, tests, documentation, translations,
permissions, tables and columns in the same change. Migrate stored rows, queued
work and connected computers that still depend on them.

A phone app is the one caller that cannot move with the change, because it is
already installed. A field or operation that a released app reads stays until a
version without it has been out long enough, and the code that stays says until
when. A server that reads unknown input refuses it plainly and never guesses.

### Package boundaries

- **Split unrelated work.** When a change gives a package a second
  job, split it. Follow a real caller through the new owner, and remove the old path
  and its copies in the same change.
- **Handlers, commands and tools are thin.** They translate what comes in, call a
  service and present what comes back. A decision two surfaces need is in neither.
- **Imports point one way.** `internal/models` and `internal/util` know nothing above
  them; `internal/db` holds queries, not the rules of a feature; the client program
  reaches the server only through `internal/client`. Do not add an import that points
  the other way, also where one exists today.
- **A constructor takes what the thing needs**, each part by its own type or by a
  function that does the one thing, never the whole agent or the whole server. With
  one implementation it returns the type itself; a caller that needs less declares
  its own small interface.
- **Add to a family the way its members are added.** A tool, an area of the API, a
  provider or a command group is a new file or folder and one line where its kind is
  registered, with no edit to its neighbors.

### Any instance can take the next request

The server may run as several processes on one database, and any of them can stop
at any moment.

- **What a later request, a retry or a restart needs is in PostgreSQL or the blob store
  before the request is answered.** Never only in memory or on a local disk.
- **Work that must happen once is claimed in the database**, can be taken over from an
  owner that stopped, and is safe to repeat. A mutex says nothing about the other
  processes. Assume that every background loop runs in each of them.
- **A cache or an open connection is fine when losing it is safe.** Say how old a cached
  value can be. A stream says how a client that comes back elsewhere learns what it
  missed.
- **When the database cannot be reached, the request fails.** Never fall back to
  memory or a remembered permission, and never answer "not found" or "signed out" for
  an outage of ours.

What is held in one process on purpose, such as the connection of a person's
computer, is named in the subsystem's page with what happens when it is lost.

### Permissions

A permission is decided on the server, before a protected record is read or
changed, also in background work and live updates. Every way in asks the same
question through the same code: the dashboard, the tools, the command line, the
apps and MCP. A screen draws the permissions the server returned and is never the
thing that enforces one. For a change to who may do what, test one who may and one
who may not, by a direct call.

### A constant is an alarm

For every number in a change, ask whether somebody may want to change it. Limits,
budgets and defaults an operator or a person would choose are settings with a
documented default, read when they are used, so that a change holds without a
release. What stays a constant is a protocol, a file format or a technical guard,
named, with the reason beside it.

## Naming

- **Acronyms follow the first letter.** If the identifier starts with a
  capital, acronyms are fully capitalized: `ReferenceURI`, `SessionID`,
  `GetFTPID`, `DKIMResult`. If it starts lowercase, only the first letter of
  the acronym is capitalized: `referenceUri`, `sessionId`, `getFtpId`. Register
  a new acronym in the lint configuration with a comment saying what it stands
  for.
- **Do not abbreviate.** `command`, not `cmd`. `response`, not `resp`.
  `request`, not `req`. Go package names are the exception and should be short.
- **No single-letter variables.** `err` is the one blessed short name, and Go
  errors should be called `err` wherever possible.
- **Name the same thing the same way everywhere.** If it is a `delivery` in the
  database it is not a `send` in the API, the command line, the dashboard or
  a translation. One idea has one name: when two features turn out to be the
  same thing, one name is kept and the other is gone from the code, the words
  on screen and the docs. A new word that collides with one already in use
  for something else (a mailbox rule and an agent's standing instruction,
  say) is renamed before it ships.
- **Table names are singular**: `agent_follow_up`, not `agent_follow_ups`.
- **A name says what the value holds and in what unit.** No bare `state`, `status`,
  `kind`, `value`, `count`, `data`, `result` or `reason`: `runState`, `messageCount`,
  `refusalReason`. Numbers carry their unit: `waitSeconds`, `sizeBytes`. Booleans start
  with `is`, `has`, `can`, `should` or `does`.
- **A person sees a name, never an internal identifier.**
- **Words a person reads are plain.** No coined terms, no internal names, and
  the background memory runs are dreams in code, docs and on screen alike.

## The dashboard

The web dashboard has its own conventions — which shared component to reach
for, where a panel's action goes, when a row action is an icon and when it is
a word — in `docs/coding/frontend-design.md`. Read it before adding a page or
a panel. A page that builds by hand what a component already does is the
change most likely to be sent back.

## The iPhone app

`ios/DESIGN.md` is the app's rulebook: system components first, the green
accent, every string in the String Catalog in all three languages.

Add each new screen to `DemoServer` and the `shoot` list in
`.github/workflows/ios.yml`. Inspect both light and dark appearances.

- **A symbol is the color of its words.** On a button: green for an action,
  red for one that destroys, grey while it cannot be pressed. On a row that
  opens a page or shows something: the text color, as the side menu's parts
  are. In a form or list row a symbol takes the app's green whatever color
  its words are, so every row symbol is given its color: a button or menu
  with `.actionColor()` (`.actionColor(isDestructive: true)` after the
  `.tint(.red)` of one that destroys), anything else with
  `.foregroundStyle(.primary)`. A destructive button anywhere carries
  `.tint(.red)` straight after it, for swipe actions, menus and toolbars.
  `node ios/scripts/check-button-colors.mjs --fix` adds missing colors.
- **A drag that moves the screen fires nothing under it.** The side menu's
  drag slides the screen with the finger, so the touch never leaves the row,
  photo or person it began on, and a tap that is allowed to run beside the
  drag fires when the finger lifts: the menu opened and so did the photo. A
  gesture that moves what is under the finger (the menu's drag, a drag to
  close a viewer) runs beside no other gesture except a scroll view's pan
  that scrolls the other way, and it does not start on something that
  scrolls in its own direction and can still scroll back. A new gesture
  says in its delegate which gestures may run beside it, and a new screen
  is tried with a swipe right that starts on a row, on a picture and on a
  sideways strip.

## The Android app

`android/` holds it: `kit`, plain Kotlin that mirrors `ios/TeaNodeKit`, and
`app`, Jetpack Compose with Material 3. `android/README.md` says how to build
it and how a section is laid out.

- **It does what the iPhone app does.** A change to a screen in `ios/` makes
  the same change in `android/`, with the same GraphQL documents, the same
  states and the same words, drawn the Android way (Material components,
  the system back gesture, snackbars). Port the logic and its tests into
  `kit` first; a screen only draws it.
- Add screenshot tests with Robolectric and Roborazzi against the demo
  server in both light and dark.
- **Every string in three languages:** `values/`, `values-zh-rCN/` and
  `values-ja/`, with the iPhone app's words.

## Comments

Record what a reader cannot recover from the code, such as a protocol
requirement or the reason for choosing one approach over another.

Exported identifiers get a doc comment starting with their name.

## Errors

An error keeps its kind. Only a real "not found" or a refusal may be answered as
one; a failure of the database, the store, the network or a canceled request is
passed on, never turned into "not found", an empty list or signed out. What it says
may be kept from the caller and logged. Only work that nothing depends on may log an
error and go on.

When moving a resolver to a direct child of `internal/api/v1api/apigraph`,
keep its literal `apigraph: ` prefix so logs and wrapped errors stay unchanged.

Say what was being tried. See [Coding standards](docs/coding/coding-standards.md)
for examples.

## The agent

The agent acts for a person, so most of its rules are about doing what that
person could do, no more and no less, without making them do it twice.

- **Few tools, many actions.** A new capability is an action on the tool
  that owns its subject, with the arguments that action needs, before it is
  a tool of its own. Every tool the model is shown costs every turn, and a
  model choosing among forty near-twins chooses worse than among ten.
- **Long results page.** A tool that can return a lot returns a part of it,
  says there is more, and takes the offset to read on. What was stored is
  never cut to fit: a document is kept whole and read in parts.
- **No ceremony for what was already allowed.** A person who attached their
  own computer or browser has authorized the agent to use it as them. A
  confirmation card is for spending money, sending as the person and
  deleting what cannot come back, not for reading a directory.
- **Proactive by default, easy to stop.** Something the agent does on its
  own (following a bill, a weekly look around town) is on without setup, and
  each kind of it can be stopped from the place it shows up, with the tools,
  the dashboard, the command line and both phone apps agreeing on what is
  stopped.
- **The person's language is for the person.** The dashboard's language sets
  the language of conversations with the person, not of the runs nobody
  reads.
- **What is in every request is the dearest place to say something.** The
  conduct in `prompts/ask.txt` and the definitions and `Guidance` of the
  core tools are sent with every request; they were about sixteen thousand
  tokens when this was written. So an instruction goes in the cheapest place
  that still reaches the model when it is needed: the description or
  `Guidance` of the tool it is about, which is sent only with that tool; a
  tool behind `tool_search` rather than a core one, unless most turns call
  it or its guidance is what makes the model think of it; a skill or a
  document read on demand for a procedure with a recognizable occasion; and
  code, a limit or a check where the call is made, for anything mechanical.
  A line added to the conduct, or a tool made core, pays for itself by
  something taken out.
- **Keep prompts short.** A prompt says what the model cannot
  work out for itself, once, in the file under `internal/agent/prompts/`
  that owns it. Report what you asked and what came back in the pull request.
- **A restart can come at any moment.** A deploy restarts the server in the
  middle of a turn, a dream or a job. A job is retried, a turn the restart
  cut short is carried on when the server is back, and new background work
  says what it does when it is interrupted.

## Storage

Keep a row pointing to each stored message, attachment, photo or recording.
Soft delete anything a person might want back.

## Invariants

- **Configuration identifiers are stable.** A domain, alias or credential `id`
  in the configuration is generated once and never changed, because stored mail
  and deliveries reference it. Editing a pattern must not regenerate an id.
- **The stored configuration is the source of truth.** It lives in the
  database, as one document, and `internal/config` defines its shape. Do not
  add a settings table of your own, and do not read an environment variable at
  the point of use: the environment says where the database is and seeds a
  first run, and everything else an operator sets belongs in `internal/config`.
- **No cloud dependency in a default code path.** S3, Route53 and GeoIP are
  optional and off. Code guarded by `if settings.Enabled` must not construct a
  client, open a file or dial anything when disabled.
- **The ACME `http-01` handler comes first.** A certificate authority fetches
  `/.well-known/acme-challenge/` over plain HTTP with no credentials. It must
  not meet authentication, a redirect to HTTPS, or a catch-all route.
- **The server secret is generated once.** It signs bounce return paths and
  every SMTP credential's password. Rotating it invalidates all of them.
- Use `example.com` or `example.net` for fixtures. Omit real names, companies,
  hosts, paths, account numbers and document identifiers even in comments,
  plans and pull requests. Keep only the engineering reason for a change.

## Tests

Write the test that would have caught the bug. A test that only proves the code
runs is not worth the maintenance.

Tests that need PostgreSQL take it from `internal/db/dbtest`, which skips when
`TEANODE_TEST_DATABASE_HOST` is unset, so `go test` still works without Docker.

Start with `t.Parallel()` unless the test or a helper changes the environment,
working directory or a package variable, or measures elapsed time.

**A test checks behavior, not a declaration.** Do not compare a constant or a list
with a copy of itself, read back a field you just set, or test only a fake: such a
test fails when somebody edits a line on purpose and never when something breaks.
Call what production calls and check what comes out. What leaves the process or
outlives it (JSON, GraphQL, a stored row, an address, a signature) is worth pinning,
through the real encoder or database.

Pass in a clock, use `testing/synctest` or Vitest fake timers, or wait for a
channel, a row or a line of output. Let `go test` time out a hung test.

**A test goes with the code it is about.** Removing a feature removes its tests. A
failing test is a finding, never a reason to delete it. A slow one is made to do
less; its limit is not raised.

Separate construction from startup so that creating a client in a unit test
cannot start a network request.

## Commits

Write the message for somebody trying to understand this change a year from
now with no memory of the conversation that produced it.

- Subject in the Conventional Commits form, `<type>(<scope>): <what now
  happens>`, under about 80 characters, saying what is different for whoever
  uses it: "fix(api): attachments answer byte ranges, so a video plays in the
  iPhone chat". The types are `feat`, `fix`, `docs`, `test`, `ci`, `refactor`
  and `chore`; the scope is the part of TeaNode (`agent`, `web`, `ios`,
  `api`, `recording`).
- A pull request is squashed into one commit on `main`, so its title is that
  subject and its description is that body.
- Body explains why the change was needed and what it costs. Describing what
  the diff does is redundant; the diff is right there.
- Note behavior that changed for an operator, and anything that has to be done
  by hand when upgrading.

## Changelog

User-visible changes get a changelog entry, and there are two places to put
one. The Changelog block of the pull request description is where most of them
belong: it is reviewed alongside the change it describes, and the release bot
collects it. Writing straight into `CHANGELOG.md` under Unreleased is the other
way, and is what somebody committing to main does. Internal refactoring that an
operator cannot observe needs neither; say so in the description and label the
pull request `no changelog`.

That entry is also what releases the change. Every push to `main` that leaves
something under Unreleased is cut into a release: the version comes from the
entries — `Added` or `Removed` means a new minor, anything else a new patch —
and the tag it pushes is what builds the binaries and the container image. A
push with nothing under Unreleased releases nothing, which is most pushes.

To see what would happen before pushing:

    .github/scripts/cut-release.sh          # says the version, writes nothing
    .github/scripts/changelog.sh 0.2.0      # the notes that version would carry

On a laptop that reads only `CHANGELOG.md`; it says so, and says why. Reading
the pull requests takes `GITHUB_REPOSITORY` and a token, which the workflow
passes it.

A major version is never inferred. Deciding that a change breaks whoever is
running this is a judgment, so it is the "Major release" workflow, run by
hand, with the word MAJOR typed into it.

## Decisions

If your change makes a choice a future reader would question, write a decision
record in `docs/decisions/` — see the README there. Larger work gets a design
document in a decision under `docs/decisions/` first.

## Reporting a security problem

Do not open a public issue for anything exploitable in mail handling,
authentication or certificate issuance. `SECURITY.md` says where it goes:
GitHub's private vulnerability reporting, on the Security tab.
