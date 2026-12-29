# Run a team of coding sessions from TeaNode

This ExecPlan is a living document. `Progress`, `Surprises & Discoveries`,
`Decision Log` and `Outcomes & Retrospective` are kept up to date as work goes
on. It is self-contained: it assumes only this repository.

## Purpose / Big Picture

A person may run dozens of Claude Code and Codex sessions on several computers.
Usually one session per project is the *lead*: it merges, deploys and deals out
work to the others. Today the Coding page lists the sessions, and the person
still has to ask the lead what is left, look in each session for questions, and
guess how much of each plan is left.

After this change the Coding page answers those questions by itself:

- what is left in each project, who does what, and which session needs a look;
- how much of each Claude and Codex plan is left, and how loaded each computer is;
- every question that waits on the person, by project, a few at a time;
- a status update from the lead in the feed, on the schedule the person set.

From the same page the person assigns work, hands it from one session to
another, asks the lead a common question with one press, and still opens any
session on any computer as before ("All sessions").

The dashboard, the iPhone and Android apps, the command line (`teanode team`)
and the agent's `team` tool, which other assistants reach over the Model
Context Protocol, all do the same things through the same GraphQL operations.

## Words used here

- *Session*: a Claude Code or Codex conversation in a pane of herdr, the
  terminal workspace manager. `docs/subsystems/coding-sessions.md` says how
  TeaNode lists, reads and types into them.
- *Project*: a name, the sessions that belong to it, and one lead.
- *Lead*: the session the person talks to about a project.
- *Account*: a sign-in to Claude or Codex with a usage limit of its own. The
  same account may be signed in on several computers, and one computer may have
  one Claude and one Codex account.
- *Computer program*: `teanode computer start`, which runs on each computer and
  answers the server (`internal/computer`).

## What a person sees

**Coding** opens on the team. From the top: accounts beside computers; the
questions that wait, by project; one card for each project; then the sessions
that belong to no project. A switch at the top changes to **All sessions**,
which is today's page, unchanged: every session of every computer, by
workspace, opened with one press.

**A project** shows what changed since the person last looked, what is left
(merging, open, in work, not started), the lead's last words with buttons for
common questions, and the tree: the lead, its sessions, and under each session
the agents it started.

**Settings of a project**: name, what belongs to it, lead, order among projects,
who may ask the person, how many questions show at once, common questions,
status updates, keep the lead running, and permission prompts for commands.

## Data

Migration `0294_coding_team.sql`, every table with a `.reverse.sql`:

- `coding_project`: `project_name`, `project_key` (short, upper case, names its
  questions, as in `KIT-7`), `session_matches` (each a repository such as
  `github.com/garden/seedling`, or everything under `git.example.com/garden`, a
  directory, or the label of a herdr workspace), `lead_computer_name`,
  `lead_pane_id`, `lead_coding_session_id`, `sort_order`, `question_asker`
  (`lead`, `session`, `nobody`), `questions_shown_most`, `common_questions`,
  `status_update_minutes` (0 is off), `status_asked_at`, `status_posted_at`,
  `is_lead_kept_running`, `command_prompt_policy` (`ask`, `always_yes`),
  `is_asking_before_delete`, `is_asking_before_sudo_or_force_push`,
  `last_looked_at`, `last_question_number`.
- `coding_question`: its project and number, `question_text`,
  `question_detail`, `suggested_answer`, `answer_options`, `is_urgent`, who
  asked (computer, pane, session, name), `question_status` (`waiting`,
  `answered`, `withdrawn`), `postponed_at`, `answer_text`, `answered_at`,
  `answered_from`, `delivered_at`, `delivery_error`.
- `coding_assignment`: work on its way into a session: the target, `task_name`,
  `goal_text`, `instruction_text`, the session it is handed from, its
  `assignment_status` (`waiting_for_handoff`, `waiting_for_idle`, `sent`,
  `failed`, `canceled`), `failure_text`.
- `coding_prompt`: every permission prompt TeaNode answered by itself.
- `coding_watch`: a session that waits for news instead of asking again and
  again: who waits, what for (`session`, `project`, `change`), and how things
  stood when it was last told.

Accounts, computers, what a session does now, and pull requests are not stored:
they are read from the computers when looked at, and kept in memory for a short
while.

## How it works

**What a computer reports.** The action `herdr_team` (feature `coding_team`)
answers with the computer's load, processor, memory, temperature and disks; the
accounts signed in, with what is left; and for each session its task name, goal,
last words, the time it last wrote, its background commands, its agents and its
pull requests. It reads files the tools write and `/proc`; it calls no model.
It never sends a token, only an account's own identifier, plan and address.

- Claude: the account is `oauthAccount` in `~/.claude.json`. The usage is in
  `~/.cache/claude-plan-usage.json`, which a status line script saves, because
  Claude Code tells the usage only to its status line. Without the file the
  usage is "not known".
- Codex: the account is `account_id` in `~/.codex/auth.json`, and the usage is
  the last `rate_limits` line in the newest history files.
- A usage window whose reset has passed is not shown as if it still held.

**What is left** comes from `gh` or `glab` on a computer that has a session in
the repository and is signed in, kept for two minutes. It is read only.

**Questions.** A session asks with the `team` tool's `ask`, or `teanode team
ask`, which knows its own pane from herdr's environment. The project decides who
may ask: a session that may not is told what to do instead. Of the waiting
questions the first `questions_shown_most` show, urgent ones first and always;
"Later" moves one to the end. An answer is typed into the session that asked,
or into the lead when that one is gone, once it waits on no form of its own. The
first answer counts: a second is refused and told who answered and when. A form
a session shows on its screen (an approval, a plan, a choice) is in the same
list, before the rest, because that session stands still.

**Permission prompts.** With `always_yes`, a prompt to run a command is answered
with its one-time yes and recorded. It never chooses "and do not ask again",
never answers a question about the work, a plan, or a prompt for something other
than a command, and leaves a command it is not sure about to the person. Only
the person turns it on, from the dashboard or a phone app: an API token, the
command line and the agent's tool are refused, since a coding session could use
any of them to loosen its own checks.

**Assign and hand off.** `/rename` and `/goal` work only at an idle prompt, so
the work waits until the session is idle and is then typed line by line. A
session with an active goal is not given another unless the person said to
replace it. To hand off, the old session is asked for a handoff note, its answer
is carried to the new one, and the old one's goal is cleared.

**Status updates.** At the interval, TeaNode types one fixed question into the
lead and looks for an answer that begins with `Status:`. The answer replaces the
project's open card in the feed and tells the phones. A lead that waits on a
form, is gone, or has not answered in ten minutes gets a card made from what
TeaNode knows itself, saying so. When nothing happened since the last card, the
lead is not asked and no card is posted.

**Waiting instead of polling.** `teanode team watch` leaves the looking to the
server: it looks every ten seconds and types one message into the session that
waits. It uses no model and works the same for Claude Code and Codex. There are
three kinds, so that two sessions can never wake each other for ever: another
session, once, when it next stops; every session of a project, for its lead
only; and a pull request, until it is merged or closed. A lead at work is told
at most every three minutes, with everything that happened in one message.

**What a session knows of this.** `teanode hook install` also installs a skill,
`teanode-team`, for both tools, and for Claude Code a status line that keeps how
much of the plan is used. A skill or status line somebody wrote is never
replaced. At its start a session is told its project, its lead or that it is
the lead, and who may ask questions.

**A project's own figures.** TeaNode knows nothing particular to a project. A
session may publish up to eight labelled figures of its own (`team publish`),
such as how long a build takes; they are shown on the project and in its status
card as they were given.

**Numbers are links.** `#12` and `!12` in what a session says become links to
the repository the session is in, on the server, so every surface has them. In
code, in an existing link, or where the repository is not known they stay as
they are.

## Milestones

1. **Look**: the computer's report, projects, the overview, a project's page
   with its tree, links for numbers. Acceptance: `teanode team` prints accounts,
   computers and projects, and the dashboard shows the same.
2. **Questions**: ask, answer, later, delivery, permission prompts. Acceptance:
   `teanode team ask` in one pane appears on the page, and the answer is typed
   back into that pane.
3. **Act**: assign, hand off, common questions, status updates, keep the lead
   running. Acceptance: an assignment to a working session waits, then arrives.

Each milestone has every surface, is tested, and is deployed when it is done.

## Validation

`make lint-ci`, package tests with `make test`, `npx tsc` and the dashboard's
tests in `web/`, the iPhone app on a Mac, the Android app's Gradle tests. Then
on a real server: open the page at 1400 and 390 pixels wide, light and dark, and
do each acceptance above.

## Progress

- [x] Plan.
- [x] Computer, storage, server, tool, command line, skill, with tests.
- [x] Dashboard, iPhone, Android, documentation.
- [x] A session's own progress as a bar, added while building.
- [x] A review by a fresh reader, its findings fixed.
- [ ] Milestone 1.
- [ ] Milestone 2.
- [ ] Milestone 3.

## Surprises & Discoveries

- Load is not processor use: a machine with a load above its core count can
  still have half its processor free, so both are shown.
- A `/rename` typed into a busy session is taken as a message.
- A text that may have been typed must not be typed again: a second handoff
  request or answer does more harm than a person having to look.
- A computer can answer while its herdr does not. Sessions then count as not
  known, never as gone.

## Decision Log

- Accounts are apart from computers, since one account may be on several.
- Deploys are not counted: projects record them in different places, and the
  lead's status update says what was deployed.
- Nothing moves between accounts by itself; a low plan is a warning with a
  button.
- Whatever widens who gets a yes without being asked (the setting, the lead, a
  handoff) is refused to a token, not the setting alone.
- Progress is only what a session says of itself, with its conversation and name
  kept beside it, so that other work in the same pane does not inherit it.

## Outcomes & Retrospective

To be written.
