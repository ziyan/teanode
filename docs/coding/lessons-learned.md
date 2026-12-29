# Lessons learned

Mistakes already made once, written as rules. Each has its reason in a line,
because a rule without its reason gets argued away the first time it is
inconvenient. Read the section for what you are about to do. What
[CONTRIBUTING.md](../../CONTRIBUTING.md) already says is not repeated here. The
rules name no person, place or incident on purpose; keep it that way when you add
one.

## Engineering

- **Fix the cause, not the symptom.** A patch that hides a problem leaves the next
  reader confused and the problem alive.
- **Match the closest existing example before inventing.** A literal in a diff that
  no neighbor uses is nearly always a helper, a constant or a convention the rest
  of the file already has.
- **Fail early and loudly, with enough to act on.** A swallowed error becomes a
  feature that silently does nothing.
- **Never cut what was taken in.** Store the whole text. Where a model or a person
  is shown a part, page it and say there is more. A silent cut caps quality in a
  way nobody can see.
- **A merge that compiles can still lose a safety check.** After merging two
  branches that touch the same function, run the tests of both, not only the
  build.
- **Do not add a dependency casually.** Each one is a way in for somebody else's
  code and costs build time. Prefer what is installed.
- **A command line tool points somewhere.** Check which server a profile names
  before trying something out: one set up for the live server will cheerfully run
  a test against it.

## Data and numbers

- **Never reword a value that came from outside.** A state, a code, a model's name
  or an error text is shown as it arrived, on every surface and in the agent's
  answers. A reworded value cannot be matched with the system it came from.
- **A bucket for the rest must not look like a value.** "All others (14)", never
  "Other": the source can send "Other" itself.
- **A yardstick that pins an exact place reports a loss that is none.** When content
  moves, because a page was split, grade the region and not the old address.
- **A reference that nothing cleans up points at nothing one day.** When a row can be
  deleted, either constrain what points at it or have readers treat a missing one
  as none.
- **A cached value says how old it can be.** One without a bound is wrong for as long
  as nobody notices.

## Interface

- **Errors and successes are toasts.** An error written into a card can be a screen
  away from the button that caused it, and the person concludes that the button
  does nothing.
- **Actions are buttons; links go somewhere.** A lone underlined word reads as text.
- **What is seldom used is behind "...".** The same rare button on every row costs
  room on all of them and invites a slip.
- **Tables stay tables on a phone.** Rows stacked into cards lose the column to read
  down and the header the filters live in.
- **Every summary opens into its items.** "1 file failed", with no way to see which
  and why, is a dead end.
- **Every page has a way back.**
- **Nothing flashes and nothing jumps.** A control that shows and goes, a spinner for
  a read of 50 ms, a list that sorts itself anew under a finger: each teaches people
  not to trust the screen. What is gated is absent until a definite yes.
- **A menu never locks the page's scroll.** The scroll bar goes and the page moves
  sideways.
- **Rows that look the same must be told apart.** Three rows that say "Device" are of
  no use. Show what differs.
- **Show only what can be acted on, or what was asked for.** A long notice about
  something a person can only wait out belongs in a small mark.
- **Say less.** A hint that repeats what the page shows costs room and is read once.
- **Check against the picture, not only the list of rules.** Given a reference image,
  compare spacing, sizes, dividers and arrows side by side.
- **Keep what was typed when an action fails.**
- **A dismissed prompt is not a failure.** No error for somebody who closed a dialog on
  purpose.
- **A browser's own prompt needs a press, not a wait.** A passkey request after a
  round trip is refused by some browsers with the same error as a closed prompt:
  fetch what it needs first.
- **A button says what it does.** "Revoke" or "Save", not "OK".

## Testing

- **A test that fails now and then is a bug, not noise.** At its second failure fix the
  race in a change of its own, instead of running it until it passes.
- **A test that depends on the time of day fails on schedule.** Make the clock a
  parameter.
- **Test what happens when the call fails halfway.** Most of the harm is there.
- **Tests touch nothing a person uses.** A test message in a real conversation is taken
  for a real one.

## Checks

- **Run each check as its own command and read its exit status.** One piped through
  `tail` reports the last line of a run that already failed.
- **A scan for secrets reads what git tracks.** Stage a new file first, or it is not
  looked at; and what was committed once is in the history for good.
- **After pushing, check that the push landed.** A quiet push hides a refusal.
- **Few, big runs where machines are slow.** Do not merge main in without a conflict,
  and do not push the fixes of a review one at a time.
- **A build that finishes can still draw nothing.** Open the page in a browser before it
  goes out.

## Deploys

- **Read what is running first, and make sure that what you deploy contains it.**
  Another session may have applied a migration yours does not know, and an older
  program refuses to start on a newer database.
- **A squash merge makes ancestry useless.** Compare with the merged base, and merge it
  in first.
- **A backup holds locks.** A dump that runs during a deploy blocks the migration queued
  behind it and takes the server down.
- **Never stop something by a pattern.** A command that matches a process by its text
  matches the shell that runs it, and other people's work.
- **Check that the version really changed.** A rollout that was interrupted leaves a new
  container that never started beside the old one still serving.
- **A deploy takes minutes.** One that takes an hour is a bug, not something to wait
  out.

## Working with others

- **Never stash, reset or check out a tree somebody else edits.** It takes their
  uncommitted work away.
- **A reviewer is read only in its instructions, not in practice.** Give one a clone of
  its own.
- **Give well described parts to a cheaper helper, then verify.** Design, direction and
  judgment stay with you.
- **Ship early, polish after.** One pass for security and lost data, then a version in
  somebody's hands. Sixteen rounds before anybody can use it is worse.

## Security

- **What the screen hides is a courtesy; the server decides.** Check every action on the
  server, and answer "not found" for what a person may not see.
- **A token narrows, it never widens.** A scope limits what a person may do.
- **Redirect only to your own paths after a sign-in.**
- **Store only hashes of tokens and codes, and compare in constant time.**
- **Limit every way in**: codes, tokens, passkeys. A code field without a limit is a
  password field without a limit.
- **Never print what a person uploaded in an error message.**
