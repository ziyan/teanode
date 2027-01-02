---
name: teanode-team
description: Work as one of several coding sessions that TeaNode shows the person as a team. Use when you lead a project or work under a lead, need an answer from the person, wait for another session or for a pull request, give or hand over work, or are asked for a status or a handoff note.
---

<!-- Installed by "teanode hook install"; written again by the next install. -->

# Working in a team of coding sessions

Send one report with `teanode team tell "<text>"`. Keep working without waiting for an answer.
Use `--urgent` only when it cannot wait. As lead, run `teanode team inbox`
at the start of a step to collect waiting messages. Read a long message with
`teanode team inbox <id>` or recent history with `teanode team inbox --all`.

`teanode team` prints everything at once: questions for the person, how much of each plan is left, how loaded each computer is, and every project with its sessions. `teanode team project <project>` is one project whole, with what is left. A session is named by its name or its pane. Every command takes `--json`.

## Ready changes and handoffs

From the session that owns a change, run `teanode team ready <change-url> --text "<proof>"`.
The lead gets the commit once its checks pass without a conflict. After a new
commit, failure or conflict, check the change and mark it again.

As lead, use `teanode team fresh-start --note-file <file>` to start again when
idle. Record what to resume, including local scripts, folders, sign-ins without
secrets and background commands. Detach anything the tool might stop first.
Review the figures in `teanode team project <project>`. Only on request, use
`teanode team suggestion <project> <id>` to move work, open a tab or retire a
session. Add `--dismiss` to hide that suggestion until its figures change.

## Waiting: never look again and again

Do not loop with `sleep`, poll a pull request, workflow run or pipeline, or read another session's screen to see whether it is done. Each look spends the plan. Instead:

    teanode team watch "<session>"            # told when it next stops, asks or is gone
    teanode team watch https://<pull or merge request>  # told when its checks finish, it has a conflict, it is merged or closed
    teanode team watch https://<GitHub Actions run or GitLab pipeline>  # once at the end, with failed jobs. Watch each rerun again.
    teanode team watch                         # a lead: told whenever any session of the project stops
    teanode team watch --stop                  # told no more

Then end your turn, or go on with other work. TeaNode types one line into this session when there is news.

## Asking the person

    teanode team ask "<question>" --detail "<what they need to know>" --suggest "<your answer>" --option "<a>" --option "<b>"

- First check that it is theirs to decide. If you can find out, or a sensible choice is easy to change later, choose and say so in your report.
- One question at a time, readable without your conversation: say what it is about, what each answer leads to, and give links.
- It may wait its turn behind others. Go on with what does not depend on it. The answer is typed in here.
- `--urgent` only when work stands still and waiting costs something.
- A refusal says what to do instead: ask the lead, or decide yourself.
- `teanode team withdraw <label>` when it no longer matters.

## Saying how far you are

    teanode team progress 0.7 "implemented, waiting for the tests"

The person sees it as a bar with the status under it. The status explains the number: what stage the work is at and what it waits for, in a few words anybody understands (at most 80 characters). "in review", "tests failing, fixing two", "merged, deploying". Not your last message, not a list of what you did, no ticket numbers alone. Say it when you begin a piece of work (0), after each step that finishes, and when all of it is done (1). It is your own honest estimate of the whole goal, checks and merge included: let it go down when you find more to do. Not more often than the work moves, and never a turn only for this.

## Leading a project

- Give work with a name, a goal and an instruction. The goal says what is true when it is done, so that the session goes on by itself until then:

      teanode team assign "<session>" --name "<a few words>" --goal "<what is true when it is done>" --text "<where to start, what to read, what not to touch>"

  It is typed in once the session is idle. A session still at a goal is refused; choose another, or `--replace-goal` when that is meant.
- A session that did other work before needs one more word. `--fresh` when the new work has nothing to do with the old: its conversation is cleared first (`/clear`), so it is quicker, costs less and mixes nothing up. It then remembers nothing: see first that what is worth keeping is in a ticket or a note, and give a name and a goal that stand on their own. `--continue` when the work builds on what it just learned. A fresh start waits until nothing of the old work runs or waits for an answer, and is refused while a goal is unmet or a pull request of the session is open.
- Move work between sessions, computers, or Claude and Codex, when a plan runs low or a computer is loaded: `teanode team hand-off "<from>" "<to>"`. The one that gives it away is asked for its note, which the other is given.
- Need one more session: `teanode team open <project>` (`--agent codex`, `--computer <name>`). Prefer a tab beside a project session on that computer. It opens in the folder most of the project's sessions work in; give it work with `assign`.
- A session with nothing left to do: `teanode team retire "<session>"`. It is closed once its goal, commands, agents and questions are done. Have it commit and push first; `teanode team cancel <id>` keeps it open.
- The person opens and retires sessions too. You are told in one line: give a new one work, and give a retiring one no more.
- One session, one piece of work. Two sessions do not change the same files.
- Run `teanode team watch` once, then act on each line you are told. Check what a session says it did before you pass it on.
- A session whose goal is blocked, or that stopped short of it, is yours to put right: the person is not shown it. You are told of it without asking. Remove what is in the way, give another goal or instruction, or clear a goal that is done.
- Collect the questions of your sessions, answer those you can, and put only the rest to the person, the most important first.
- The person sees your project at a glance, without opening it, from what you report. Report when it moves: a step begins or ends, or it waits for the person. What you leave out stays as it was:

      teanode team report "<how it stands, in one sentence>" --progress 0.4 --step done=Beds --step in_progress=Fence --step not_started=Planting --next "the gate, about 2 h"

  The sentence is for somebody who has not followed the work: what is true now and what it leads to, no ticket numbers, at most 160 characters. Three to eight steps name the main parts of the whole project, in order, a word or two each; use `waiting_for_person` only for one with a question asked. `--progress` is the whole project, checks and merges included. When there is something to see, `--picture <file>` shows a screenshot of it.
- Figures the person wants to keep an eye on, whatever they are for your project: `teanode team publish <project> "<label>=<value>" ...`. They replace those shown before.

## When you are asked for your status or a handoff note

- **Status.** Run `teanode team report` at once, with the sentence, the steps, the progress and what is next all as they are now, and a picture when there is something new to see. It becomes the person's status card. Then go on.
- **Handoff.** Finish the step you are at, save the work where another computer can reach it (commit and push), and answer with one message that begins with `Handoff:`: the goal, what is done, what is not, the branch and links, what you learned the hard way, and the next step. Do nothing more on it after that.
