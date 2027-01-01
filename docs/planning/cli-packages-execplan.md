# Split the client commands by area

A contributor should find a command, its helpers and its tests in one directory
under `internal/cmd`. A person running the client should see exactly the same
commands, flags, defaults and help.

## Progress

- [x] Capture the client tree and measure one edit before moving code.
- [x] Move shopping, search, notes and reminders. Share output capture in tests.
- [x] Move calendar, contacts, circles, sharing, photos, recordings, finance and passwords.
- [x] Move mail, mailbox, delivery, reports, audit, templates, layout and domain administration.
- [x] Move agent memory and knowledge. Keep surveys, goals, prices and background work in the agent parent.
- [x] Move accounts, access, sign-in, settings, services, sync, server management,
  upgrade, API, links and version.
- [x] Move agent chat, feed and integrations, with the ordered agent constructor.
- [x] Move terminal.
- [x] Move journal, health and location.
- [x] Move agent memory, knowledge, team and computer.
- [ ] Move hooks last and repeat the measurements.

## Decision Log

Keep the ordered list in `cmd/teanode/main.go`. Each entry calls its area's
constructor returning `*cli.Command`. This keeps help order explicit. The server
administration package stays in `internal/cmd/server`.

Keep `internal/cmd` for shared client connections, profiles, output, prompts,
argument parsing, logging and exit errors. Areas import it and call the API
through `internal/client`. The shared package imports no area. Move a helper
used by one area with that area.
Put shared test fixtures in `internal/cmd/cmdtest` as needed.
Neither fixtures nor commands import sibling areas. A parent such as agent can
assemble child commands. Tests may import the API for parity checks.

## Plan of work

First extract the client constructor without changing its contents. Record
the complete tree in `cmd/teanode/testdata/command_tree.golden`. Each row shows
its name, depth and flags. Its digest covers the full path, aliases, defaults, flag
properties, action and hook presence and exact help. Fix the build version so
a release alone cannot change the fixture. The
test prints the changed path and help on a mismatch. Prove the
test fails on a changed default, then undo that edit. Never refresh the
fixture during a move.

Start with shopping, search, notes and reminders.
Move calendar, contacts, circles, sharing, photos, recordings, finance and
passwords next. Then move mail, mailbox, delivery, reports, audit, templates,
layout and domain administration. Follow with accounts, access, sign-in,
settings, services, sync, server management, upgrade, API, links and version.
Then move journal, health and location.
Split agent by subcommand family, including chat, memory, knowledge, feed
and integrations. Finish terminal, team, computer and hooks after coordinating
overlapping edits. Get approval before moving the session and hook commands.

For each group move the constructors, callers and tests together. Keep tests
that compare several areas at the point that assembles them. Update
`docs/reference/project-structure.md` and check import rules for each package.

## Validation and recovery

From the repository root run these after each move with the Go version in
`go.mod`. Expect no failures, no lost parity cases and identical golden bytes.

    go build ./cmd/...
    go test -count=1 ./cmd/... ./internal ./internal/cmd/...
    make lint-ci

Compare test names across directories. Revert a failed group and retry it
in smaller pieces. No stored data changes.

Before and after, count production Go lines per directory under `internal/cmd`
and report the largest. Warm the build and test caches on the same machine.
Three times, append a distinct comment to `shopping.go`, time
`go build ./cmd/teanode` then `go test -count=1` on its package, and restore
the file. Report wall time ranges and medians with database availability.

## Surprises & Discoveries

The alias test listed only part of the client. It now walks the same list as
the program in `cmd/teanode`, so it covers new packages automatically.

Date ranges and currency formatting have callers outside finance. They stay
in the shared package with their tests.

The password tests use a package test entry point to reuse derived keys.
It moved with those tests to preserve their cost. The contact account parity
test compares contacts and photos, so it now runs in `cmd/teanode`.

The client uses `internal/cmd/instance` for the running server. Both programs
use `internal/cmd/version`. Groups and roles share `internal/cmd/access`.

The agent parent assembles the full tree and tests wiring across families.
When moving hooks, move the bodies of `codingPlaceAt` and `computerNameOf`
into their exported helpers. We removed the forwarding functions for
knowledge, survey, dream, `readValue`, `plural`, `splitList` and `indent` when
moving graph commands. Computer uses `DescribeStorageBytes` and shares
`ResolveComputerTarget` with terminal. Remove
`resolveCommandTarget` once computer and hook commands use the exported helper.

The offline DKIM test shares database setup with the local profile and hook
tests. It runs in the external test package for `internal/cmd` so the setup
stays in test files and the shared package does not import commands.

Health, journal and location keep their parity tests beside their commands.
Team and computer now use shared session identifiers. Computer and hooks share
process detachment. The personal profile check stays shared with terminal.

## Outcomes & Retrospective

The largest package was `internal/cmd` with 48,739 production lines and 443
declared tests. In three runs with eight processors, Go 1.26.12 and no test
database, rebuilding took 2.73 to 4.79 seconds (median 3.27). The package
tests took 26.26 to 27.54 seconds (median 26.64), including compilation and
linking. The tree covers 1,678 commands including built-in help commands.
