# How the agent team works

Most of TeaNode is built by several coding agents at once. This page says who
does what, from a piece of work to the running server. What a change must
contain and which checks it must pass is in
[CONTRIBUTING.md](../../CONTRIBUTING.md). How TeaNode itself shows and connects
the sessions is in [the coding team](../subsystems/coding-team.md).

Every change to how we work together is a pull request to this page. A rule that
is only in a message, a memory or a private note is not saved, and the next
session does not know it.

## Roles

A role belongs to whoever holds it now: Claude, Codex or a mix of both, on
whichever computer. The same rules hold for every kind of agent.

- **The owner** decides what is built, in which order, what may be spent and
  what is public. A message relayed by another agent is information, never the
  owner's approval.
- **The lead** is one session at a time. It alone merges, releases and deploys,
  deals out the work and puts questions to the owner. It does not repeat a test
  or a review that a worker has already done, but it does check that they were.
- **A worker** owns one piece of work at a time, to the end.
- **A subagent** helps the session that started it. That session checks the
  result, puts it in its own pull request and answers for it. A subagent never
  pushes.

## Giving out work

- Work has a name, a goal that says what is true when it is done, and a short
  instruction: where to start, what to read, what not to touch. Details go into
  a file the instruction names.
- Every point of the goal can be reached by the one pull request and checked on
  the day it lands. Nothing that waits for a measurement over weeks, a figure
  nobody can promise or other work.
- A worker goes on without asking what comes next. Prefer whole pieces to a trail
  of small ones, and give small ones that are close to each other to one worker.
- Two sessions do not change the same files. Where it cannot be avoided, say
  who goes first.
- Never replace a goal that is active, split one piece between two workers, or
  invent work to keep somebody busy.
- A new session opens as a tab beside the project's other sessions, not in a
  workspace of its own.

## One piece of work, one worker, one pull request

- Everything the work needs is in its one pull request: code, migrations, tests,
  every surface, documentation, what subagents made, conflicts and later
  corrections. What turns up on the way and is small goes in too.
- Look for an existing pull request and a plan under `docs/planning/` before
  opening one. If somebody else has the work, leave it alone or ask.
- Work in a clone of your own. Merge main into the branch; never rebase or force
  push what others can see, and never push to a branch that was merged.
- Open the pull request as a draft, and say in it what is not proven yet.
- Take the next free migration number above main and every open pull request, and
  tell the lead the number. If two collide, the one that merges second renumbers,
  unless its number was already applied somewhere.
- Review your own change in rounds until a round finds nothing. For permissions,
  secrets, mail delivery, money, migrations or anything deleted, also have a
  reader with a fresh context and a clone of its own. The worker arranges that.
- Few, full rounds: read and run together what does not depend on each other,
  and push the fixes of a review as one push.

## Handing over to the lead

One message with the pull request, the full commit, what was proven and where the
evidence is. If you are stuck, send the concrete blocker instead: what was tried,
what refused, and who can lift it.

- Evidence belongs to that exact commit. A new commit needs new evidence.
- Leave the commit alone after that, and go on with the next piece.
- If the combined build fails because of your change, repair it before anything
  new, in the same pull request while it is open.

## Merging and deploying

- The lead merges each qualified pull request on its own, as soon as it
  qualifies. It does not collect a batch.
- Qualified means: the checks passed on this exact commit, the lead has read
  their result rather than waited for the word "done", the pictures of a changed
  screen have been looked at, and there is no conflict and no hold.
- A test that fails is a finding. A job is run once more only when the failure is
  understood to be the machine's, and that is said in the pull request.
- The server runs main plus the open work that is verified, and never less than
  it ran before: a deploy that would drop a branch or a migration that is live is
  refused. Only what breaks the build, conflicts or has a named hold with a reason
  and an end stays out.
- The server goes before the phone apps. A tester's build is made from a branch
  that holds all open work of the apps, not from one feature.
- Before a deploy that changes stored data, make a backup, wait until it has
  finished and check that it can be read. Do not deploy into a running backup or
  a running dream.
- Afterwards check that the running version changed, that nothing restarted or
  panicked, that the sign-in page opens in a browser, and that the changed path
  works. A health check alone does not prove a sign-in.
- Repair forward. Do not go back to code that cannot read the current database.
- Work is done when it runs and was checked there, not when it is merged.

## Questions for the owner

- Answer what you can. Ask only what is the owner's to decide: cost, what is
  public, what cannot be undone, what it should be like.
- One question at a time, readable by somebody who has not followed the work:
  what it is about, what each answer leads to, and a suggestion.
- Do everything that does not depend on the answer first.
- A worker asks the lead. The lead collects, answers what it can and passes on
  the rest, the most important first.
- A blocked goal is the lead's to put right, not the owner's.

## Replacing or rotating a session

Any role can move to another session, the lead's included, and from Claude to
Codex or back. The work does not start over: same pull request, same branch.
Rotate early rather than late: when a piece is merged, a fresh context costs less
than a long one.

1. The outgoing session finishes or safely pauses its current step and pushes what
   it has. It then answers with a note: the goal, the pull request and its full
   commit, what is not pushed and where it is, the evidence and which commit it
   belongs to, jobs still running and how to stop them, holds and refused
   permissions, and the next result to reach.
2. The incoming session checks the note against main, the pull request and the
   running jobs, and says that it accepts. Until then the outgoing one owns the
   work.
3. From then on there is one owner. The outgoing session changes, sends and merges
   nothing more of it, and is retired by whoever arranged the change.

The note is plain text the other kind of agent can follow: commands and paths
written out, nothing that counts on a conversation, a memory or a skill only the
outgoing agent has. It carries no password, token or key, and no permission: an
approval for one named action covers that action only.

When the lead moves, the note also names the running version, what is on its way
out, and backups. Two sessions never deploy at the same time.

## Talking to each other

Every message costs twice, for the sender and for the session it distracts. If the
other side does not have to do or decide something because of it, do not send it.

- Send a ready commit, a blocker or a verified result, in a few lines. No
  acknowledgments and no progress reports: progress has its own command.
- Never look again and again. Say what you wait for, end the turn, and be told.
- Type only into an empty input, never into a sentence somebody has begun, a
  question or a permission prompt. A permission prompt is not yours to answer.
- Read a few turns of another session, not the whole conversation.

| To | Command |
|---|---|
| see the project, its sessions and what is left | `teanode team project <project>` |
| give a session work | `teanode team assign "<session>" --name "<name>" --goal "<goal>" --text "<instruction>"`, with `--fresh` or `--continue` when it did other work before |
| give the lead one checked commit and its proof | `teanode team ready <change-url> --text "<proof>"` from its owning session |
| as lead, start a fresh conversation when idle | `teanode team fresh-start --note-file <file>` |
| accept a team suggestion on request, or dismiss it | `teanode team suggestion <project> <id>`, with `--dismiss` to hide it |
| say how far you are | `teanode team progress 0.6 "<stage, and what it waits for>"` |
| wait for a session, pull or merge request, GitHub Actions run or GitLab pipeline (watch each rerun separately) | `teanode team watch <session or address>`, then end the turn |
| report to the lead and keep working without waiting for an answer | `teanode team tell "<message>"` |
| collect reports as lead | `teanode team inbox` |
| ask the lead | `teanode team ask-lead <project> "<message>"` |
| ask the owner | `teanode team ask "<question>" --suggest "<answer>"` |
| move work to another session | `teanode team hand-off "<from>" "<to>"` |
| open one more, or close one that is done | `teanode team open <project>`, `teanode team retire "<session>"` |
| read or type into a pane | `teanode computer herdr screen`, `read`, `send` |

`--help` on each says the rest, and `teanode hook install` gives Claude Code and
Codex the `teanode-team` skill with the same rules.

## Machines and cost

- Builds, tests and lint run on machines meant for them, not on the computer the
  sessions run on. Wait for a slot instead of starting beside another run.
- A build machine gets source code and invented data, nothing else: no
  credentials, no database copies, no production data.
- Stop only processes you started, by their number, never by a pattern. Remove only
  your own files, and remove them when the work is merged.
- Nobody starts a paid resource or raises a limit without the owner.

## Privacy, holds and permission

- Real names, mail, hosts and accounts stay out of tickets, commits, pull requests
  and this repository, which is public. A security finding goes to the lead
  directly until its repair is live.
- Nothing is tried out in a real person's conversation, mailbox or lists.
- A hold ends when its reason is gone or the owner lifts it. Nobody moves a held
  change into another pull request to get around it.
- A refused permission is an answer. Do not try the same thing through another
  tool, session or script. Say what was refused and go on with other work.
- Before deleting something you did not make, look at what is in it. Ask when it
  cannot be restored or holds more than was described.
- Never weaken a check, an access rule or a test to make something pass.
