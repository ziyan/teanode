# Agents

An agent is one person's. One row in `agent` per account, made the moment they
turn it on, holding what is about them: its name, their standing
*instructions*, the language and voice it writes in, their own categories,
how they want to be told things, and the operator's limits on them.

Nothing about a mailbox reaches a model until two switches are on. An operator
configures a provider and turns `agent.enabled` on, which by itself enables
nothing for anybody; then each person turns their own agent on, and grants it
each mailbox separately. `docs/decisions/20260910-agents-belong-to-people.md`
says why the agent is the person's rather than the mailbox's.

## What it may reach

A *source* is something the person has granted. Today a source is a mailbox:
`Mailbox.Agent` is an `AgentMailbox`, and `Granted` is the switch. Beside it
sits that mailbox's own policy, because a person may want sorting on one
address and answering on another:

    Granted       the agent may read this mailbox and act in it
    Triage        sort what arrives: category, priority, needs a reply
    Summaries     a summary per conversation, rewritten as it grows
    DraftReplies  a draft the person sends themselves
    Search        vectors for search by meaning
    Research      a read-only run that gathers context before a reply
    AutoReply     a policy: scope, categories, hold, caps

A calendar and an address book are sources in the same sense, with a switch
each: `calendar.agent_granted` and `addressbook.agent_granted`, one per
collection, because a person may keep a work calendar and a family one and
mean different things by them. They carry no policy — a mailbox's policy says
what to do with what arrives in it, and nothing arrives in a diary — so the
agent's page lists them beside the mailboxes with a switch and nothing else,
and `teanode agent source allow calendar` is the same switch from a terminal.

Until a collection is granted the tools refuse it, in words the model can pass
on: "they have not given you their calendar". The prompt says which ones it
has, so it neither ignores a diary it was given nor spends a turn being
refused one it was not.

What it may then do: read the agenda, say when they are free, and put
something in, change it or take it out. Anything that would send mail —
inviting people, or telling the ones already invited that a meeting has moved
or is off — is *outward*, so the person is asked first, and an event with
guests on it is refused outright until the call says they are to be told.
`docs/subsystems/calendar.md` has the reasoning.

## One tool per thing

The catalog is the request: every tool in it is a paragraph the model reads
before it decides anything. It grew to eighty-four names, of which seventeen
were the operator's domains — a verb apiece for domains, addresses,
credentials and the queue — and a model choosing between eighty-four
near-identical names chooses worse than one choosing between fifty.

So a tool is one thing, and its first argument is the action:

    domain      list, get, add, update, remove, dns
    alias       list, match, add, update, remove
    credential  list, create, update, remove
    queue       list, retry
    rule        list, add, update, remove, test, apply
    user        list, add, update, remove
    calendar    agenda, free, add, edit, remove
    mail_audit  search, get, content, mark
    account     get, update
    settings    get, update

Two things survive the merge, and they are the two that matter. **The risk is
the action's own**: reading a diary is a read and taking an appointment out of
it cannot be undone, so the tool's declared class is the gentlest of its
actions and the call is priced by the one in hand. A call nobody can parse
takes the strictest class any of its actions carries, so that writing a call
badly is not a way past the question. **The permission is the action's own
too**: the catalog offers the tool to anybody one of its actions would admit,
and each action checks its own before it runs.

A tool that already takes an `action` of its own — `folder_manage`,
`group_manage`, `mail_act` — cannot be an action of another, because the two
fields would collide; the code says so and refuses to build such a catalog.

`internal/agent/tools/merged.go` is the whole of it, and
`tools.Renamed` maps every old name to what it became, so an operator's
policy written before the merge still means something.

## Sorting, and the two words that earn a rule

Triage answers with a category from a fixed list -- personal, work,
newsletter, notification, receipt, promotion, social, invitation, phishing,
junk, other -- plus whatever the person has added. Fixed so the chips
translate and a rule written today still means the same thing next year.

Two of them are there for one purpose. **Phishing** is a message written to
take something by pretending to be somebody it is not, and the tell is the
sender against the claim: a password notice about an address at one domain,
sent from another. **Junk** is mail nobody asked for from somebody with no
reason to write, which is not the same as a promotion -- a promotion comes
from a sender the person actually deals with, however much of it there is.

Neither is a verdict from a check. The spam filter and DMARC run first and
refuse what they can; what reaches the agent is the mail that passed both and
is still a lie. And neither files anything by itself: the agent says what a
message is, and a **rule** says what to do about it, because filing belongs
where the person can see it, change it and turn it off.

Every mailbox starts with that rule, called **Phishing and junk**:

    category matches ^(phishing|junk)$  →  move to Junk, mark read, stop

It is switched on from the first day, and it is safe to ship switched on
because nothing but an agent ever sets the category it asks about — on a
mailbox with no agent it matches nothing at all. A mailbox that already had a
rule of its own about these categories kept it. Like any other rule it sits in
the list, says what it does, and can be changed or switched off.

## Three switches, in order

A feature has to pass all three:

1. **The deployment.** `agent.features.*` — `triage`, `summaries`,
   `draftReplies`, `search`, `research`, `autoReply`, `ask`, `schedules`,
   `browser`, `connectedServers`, `computer`, `chatApps`. Unset means on.
   `agent.enabled=false` is the kill switch: queued work waits and held
   replies are cancelled.
2. **The permission.** `agent:use` lets a person have an agent, grant it a
   mailbox and talk to it; it is on the Member role by default. `agent:audit`
   is the operator's view of everybody's agents — state, usage, limits, the
   switch-off — and never their content. It is on the Operator role.
   `agent:observe` is content, read-only: every person's main and named
   conversations, goal conversations and runs, listed with a time range, a
   kind, "running now" (a turn in flight on any instance, from `agent_turn`)
   and a list of the turns that ended in a failed note, and openable with the
   composer replaced by a note ("You are observing it and cannot write
   here"). Chats between people are never listed or opened. Every read of
   another person's conversation writes an `audit_log` row, action
   `agent.conversation.observe`, folded to one per reader and conversation per
   ten minutes (`TakeThrottleWait`, which waits for a parallel read of the
   same conversation rather than skipping the row); the server-log line stays.
   Reading it, following its events and asking for the previews of its links
   each write the row; the lists (`ListAllAgentRuns`, `ListFailedAgentTurns`)
   do not. `agent:act` implies observing, and adds a word with their agent as
   them: the same tools, the same permissions, logged each time as the
   operator speaking as that person. A send or a reaction with `agent:observe`
   alone is refused. Opening another person's conversation in the apps is
   always read-only, `isObserved` is true even for a holder of `agent:act`, so
   nobody types as someone else by accident from a screen; speaking as the
   person stays possible for `agent:act` through the API and CLI, which say
   whose conversation it is.
   Both are on the Administrator role only (migration 0283 gives the
   Administrator `agent:observe`), for the operator of a private server
   debugging what an agent did. The `/manage/agent` page in the management
   rail has the tabs: agents, use and cost, Oversight (running now, recent,
   failed turns; the range, the kind and the pages are in the address),
   jobs given up on. (`/chat` is the person's chats with their agent and with
   people, a row at the top of the mailbox's rail; `/agent` forwards there.)
3. **The person.** Their agent's own switch, and the policy on each source.

An operator can also switch one person's agent off (`OperatorDisabledAt`),
which they cannot undo themselves, and give them a budget of their own.

## The person's agreement to the AI provider

The three switches say whether a feature may run. A fourth question comes
before any model is asked: has this person agreed that what the assistant
works with may go to the AI provider the operator configured? The server
sends a person's words, attachments and what the assistant reads for a request
(mail, calendar, contacts, notes, documents, photos, finance, location visits,
health records, recordings) to that provider, and the apps never talk to a
provider themselves. Apple's review asks for explicit consent before personal
data goes to a third-party AI service, so the person is asked once, on the
dashboard, the iPhone app or the Android app, and the answer is kept on the
account (`user.ai_consent_at`, migration 0288) and shared by all three. Nobody
is assumed to have agreed, existing accounts included.

The screen lists the services the operator configured (`ReadAIConsent`,
`providers`: the enabled providers that a model role or voice names, the
company's name once each, `isSelfHosted` for a model at the operator's own
address, `usedFor` the roles it has here, and the `privacyUrl` the operator configured on the provider),
says what is sent, says nothing is sent for ads, and offers Allow and Not now.
What was agreed to is stored with the time (`user.ai_consent_providers`): a
service the operator adds later is not among them, `isConsentNeeded` is true
again, and everything waits until the person agrees to the new list. Removing a
service asks nobody, and a server with no service configured never asks.
Each client asks as soon as it opens on the account, since nearly every screen
uses the assistant; "Not now" lasts until it opens next, and a refused turn
asks again at once. `isConsentNeeded` is false for somebody who may not use
the assistant, or while it is switched off, so they are never asked.
`GiveAIConsent` is the person's own word, so it is refused to an operator
signed in as them, to a command the agent ran and to the agent's own
operations; the agent has no tool for it. `WithdrawAIConsent` turns the
person's agent off and cancels its queued work, the way the agent page's
switch does, and agreeing again leaves the agent off.

Until they agree, the server holds at these places, and nowhere else needs to:

- `Agent.Ask` (`ask.go`) refuses every turn, the person's and the ones the
  agent starts for them (goals, schedules, speaking first, research), with
  `ErrAIConsentRequired`, whose message begins `ai_consent_required`. The
  clients show the consent screen on that token.
- `Agent.execute` (`agent.go`) is the worker's one entry for background jobs.
  A job whose owner has not agreed returns a quiet deferral of a minute
  (`waitForAIConsent`), which is not a failure and is not logged, so the queue
  keeps its jobs and they run once the person agrees. Only sending a reply the
  person already approved is exempt, since it calls no model. A person who
  withdraws while a job runs gets the same wait: `outcomeForJob` requeues a job
  that returned `ErrAIConsentRequired` without a failure.
- `RequireBudget` (`policy.go`) is called before the first model call of every
  path that does not go through the two above (a drafted reply, the voice and
  live transcription sockets, spoken answers, voice messages), and refuses
  with the same error.
- `Agent.embed` and the search by meaning behave as if there were no embedding
  model: the text is not sent, and the keyword search that runs beside it
  answers.

A turn a member asks in somebody else's chat is held to the agent owner's
agreement, since it is the owner's provider that receives it; the member's own
agreement is not asked there.

## What a message carries that belongs somewhere else

An invitation with a `text/calendar` part in it is read at delivery and
becomes an event (`docs/subsystems/calendar.md`). Most appointments never
arrive that way. They arrive as "shall we say Thursday at four", and most new
telephone numbers arrive at the bottom of a signature.

Sorting answers `extract: true` when it thinks the words carry one of those,
and a run of its own then reads the message with the diary and the address
book to hand — so that an appointment already in the calendar is not offered
again, and a number for somebody already in the address book is offered as a
change to their card rather than a second card. What it finds goes onto the
insight as a **proposal**, and the reader draws a card from it: the fields
filled in and editable, the line they came from quoted underneath, "Add to
calendar" or "Save contact" beside "No thanks".

Nothing is written until that press. A message is a stranger's words, and an
appointment put into somebody's diary because those words mentioned a day is
how a calendar stops being trusted — the same reasoning as the hold window on
an automatic reply. `SetMailProposalStatus` records what the person did, so a
card they have dealt with does not come back.

## Telling the person, unasked

Sorting reads every message and says nothing, which is right for almost all
of them and wrong for a few: a notice about an illness in a child's class,
or fourteen sign-in codes overnight that nobody asked for. For those the
agent speaks first. `docs/decisions/20260929-the-agent-tells-the-person-what-their-mail-says.md`
says why it is built this way.

The agent also starts a conversation for reasons of its own
(`internal/agent/speak_first.go`): its introduction, a new phone's tour, a trip,
a memory check, an idea. The person need not have the app open, since what it
says reaches their phone. It holds to its rules all the same: not within half an
hour of their last word, never while snoozed, and each subject (the
introduction, a waiting goal, a fact, an idea) once: there is no gap of a day
between turns and no quiet hours, since a card lands in the feed at any hour and
the phone's own Focus or Do Not Disturb decides whether it makes a sound.
Somebody with no phone taking notifications and no chat app could
not read it, so for them it waits until they come.

A trip (`speak_first_trip.go`) is spoken about up to three days ahead with a plan
worked out in hours, and once more the day before with what has arrived since,
reading the pages the host's messages link to.

Two things make a **candidate** (`internal/agent/alert_candidate.go`). The
sorting says a message is worth telling now or today (`alert_signal` on the
insight), or a count notices a **burst**: five or more messages received
in six hours from one address whose subjects differ only in their digits,
which no single message's sorting can see. Mailing lists, replies, Junk and
Trash, subjects with fewer than three letters once the digits are out, old
mail moved in, and anything older than a day never make one. Nothing is
decided there.

**What a skill watches** makes candidates too. A skill may declare
`watches:` beside its tools (the format is in `internal/skills/watch.go`):
what it watches, which of its own tools lists what arrived since a moment,
which reads one item, and whether an item is judged like mail or with the
watch's own guidance. For each person with alerts on, the **watch** job
(`internal/agent/watched_item.go`) runs every watch of every installed,
enabled skill on its cadence, on the computer the person chose for the
skill (or the only one attached) when the tools run commands, and only the
tools the watch names. A watch is held to what a turn is held to: one
whose tools make a request that is not a read, or whose commands the
command judge says would send something or destroy something, does not run;
the judgement is had once per command and kept. Gmail watches
new mail, archived included; Link by Stripe new transactions; Mattermost new
mentions; GitHub new notifications. A watch's first look only takes note of
what is there. Every look is recorded, and the next starts shortly before
it (longer for a source whose items turn up late with an earlier date),
judge each item new in its id and version (a thread with a new reply is
judged again), newest first, every one of them, noting without judging
what is older than an alert could be news for, and make a `watched` candidate of what is marked `soon` or
`now`, carrying the item as it was judged (`agent_alert_candidate.watched_*`),
since it is not stored here. `agent_watched_item` records what each watch
has looked at.

The **alert job** (`internal/agent/alert.go`) waits two minutes for
candidates to gather, so that three messages about one incident are one
alert, then asks the synthesize model once, with the person's triage
memories, their calendar for the next three weeks, what memory holds about
each candidate (looked up one by one, since one search for every sender
finds none of them), and what they were told this week with what they
answered. The sorting and a watch's judgement read the same calendar and
look their one item up the same way, so a charge for a booked trip is not
called unexpected at any of the three. The model writes the alerts in the agent's voice; the
code keeps the bounds, because a model talked into interrupting somebody
by a stranger's message is what bounds are for:

- no count a day and no night: every alert the model decided on is
  delivered at once, the urgent first (a sixth in a day included), and the
  phone's own Focus or Do Not Disturb decides whether it makes a sound;
- nothing said twice in a week under the same subject key, unless the model
  says what changed;
- no web address, host name, link shortener, email address or telephone
  number, whatever the model wrote;
- nothing the person muted.

The job decides nothing while a turn runs in the main conversation, and
comes back a minute later; candidates that may not wait are read first,
and anything older than a day when the job comes to it is dropped as no
longer news.

An alert is written into the main conversation under an `[alert]` line
that names it,
recorded in `agent_alert` in the same transaction, heard by the drawer as a
turn, and sent to the chat app the person linked, which carries every turn
of the agent's own (`internal/channel/relay.go`).

**The person's say.** Alerts are on for every agent (`isAlertsEnabled`) and
for every mailbox the agent sorts (`AgentMailbox.alerts`, absent meaning
on). There are no quiet hours and no daily most: `alertQuietStart`,
`alertQuietEnd`, `alertDailyMost`, `lookAroundWeekday` and `lookAroundTime`
are no longer used, still answered by the API for one release and ignored when
sent.
Saying an alert was theirs, or that it is handled, settles that alert and mutes nothing: the next decision reads their answer. "Don't tell me about these" is a **mute**, a row of `agent_alert_mute`
naming a sender's address, a domain (and its subdomains), a subject key, or
a kind: `burst`, or a category of the sorting such as `notification`. The
candidate step and the alert job both read the mutes, and what matches is
dropped with the reason `muted`. A mute is a row rather than a memory the
model is shown, so it holds however the next message is worded, and it can
be listed and taken back. Every alert records what it covered in terms the
model's wording does not change (the burst keys, the senders' addresses and
domains, the sorting's categories), and muting an alert names those: the
burst of an alert about one, the sender of an alert about a message, not
the subject key the model chose, which the next alert may word
differently. A target named without a scope is read as an address, a
domain, or else a subject. The same operations serve every door: the
agent page's Alerts tab (the switch, then what
was said and what is muted), the Mail tab's switch per mailbox, `teanode agent alert` and `agent settings
set`, and `agent_profile`'s `no_alerts`, `alerts_on`, `mute_alert` and
`unmute_alert`, which the agent calls when the person answers an alert with
"stop telling me about these".

**Follow-ups.** Some of what mail says is not one moment but a situation that
unfolds: a bill due on a day, a parcel on its way, a form to return, an event
coming up. The agent keeps these in its own list, `agent_follow_up`
(`models.AgentFollowUp`), with a kind (`bill`, `parcel`, `deadline`, `event`),
a title, a day, and what the kind has (payee and amount, carrier and tracking
number, place). The extract job writes them from mail the sorting flagged
(`internal/agent/extract.go`), one row per situation, found again by a key
that `FollowUpKeyOf` makes the same way for mail and for people. Later mail or
a matching bank transaction closes one (`follow_up_payment.go`), and a daily
sweep (`follow_up_sweep.go`) marks a bill overdue or a parcel stalled and
writes `follow_up` candidates for what is due to be said, plus a roundup of
the week's events and deadlines on Sunday evening; those pass through the
same bounds and mutes as every other candidate. The person sees and changes
the list through `ListAgentFollowUps`, `AddAgentFollowUp` and
`StopAgentFollowUp` (the same permission as the alert mutations): the
Following list on the Alerts card and in the TeaNode phone app's alert settings,
`teanode agent follow list|add|stop`, and `agent_profile`'s `list_follow_ups`,
`add_follow_up` and `stop_follow_up`. Stopping one keeps its row, in the state
`stopped`, and nothing more is said about it. A kind of them is muted with the
kind mutes `follow_up` (all of them), `bill`, `parcel`, `deadline` or `event`,
and the mute offered on an alert about a follow-up is its kind.

**The look back.** So the list is useful the day follow-ups ship, the worker
looks, every ten minutes, for an active agent with alerts on whose
`agent.follow_up_backfilled_at` is empty (`follow_up_backfill.go`). It claims
that column with one conditional update, so it runs once per agent, and
queues ordinary `extract` jobs, 20 seconds apart, for every message that
triage already stored an insight for, newest first, in
mailboxes the agent reads: those with the extract flag, plus those whose
category or subject has a bill, shipment, form, RSVP or notice word (a net
for this alone, no model), never junk, phishing, promotions or anything in
Junk or Trash. Nothing is triaged again. Reading a message twice is safe:
follow-ups are found again by key, and `ReplaceMailProposals` replaces the
waiting offers and leaves out any the person already accepted or dismissed.
A parcel more than a week late, an event or deadline whose day went, and a
bill long past are let go by the sweep without a word.
`BackfillAgentFollowUps` and `teanode agent follow backfill` run it again on
demand, for someone who turned alerts on later.

**The look around.** An ordinary goal, called "Look around", on set times
(Thursday at 17:00 in the person's zone unless they chose another day and time
before it became a goal). Migration 0285 made one, built in, for each agent
that was on and had alerts on. Its words tell a turn to find the person's town
from the place they labeled home or from memory, to search the web with the town
and the kind of thing and nothing else, to post the best of what it finds to the
feed with the feed tool, and to add a follow-up with `agent_profile`'s
`add_follow_up` for anything with a day. It is on the Goals screens, where its
words and time can be changed or the goal dropped; there is no job of its own
(`nearby` is gone), no weekend message, and no kind mute `nearby`. A follow-up
it adds is told in the Sunday roundup like any other.

## Runs

Everything a model does happens inside a *run*. There are two shapes.

**A turn** is a person talking: `Agent.Ask` starts an `AskRun`, which streams
events back to whoever is watching and can stop to ask a question or for
permission. `docs/subsystems/the-ask-loop.md` is the whole of it.

**A job** is work nobody is watching: a row in `agent_job` claimed by one
instance and run to completion. The kinds are `triage`, `research`,
`summarize`, `embed`, `reply`, `send`, `goal`, `backfill`, `remember`,
`ingest`, `dream`, `alert` and `noop`. `docs/subsystems/jobs-and-schedules.md` covers
the queue.

There is no third shape. **Every model call is a turn of the same loop**, in
a conversation of kind `run` (`docs/subsystems/conversations.md`): a job's
calls, the dream's hundred and fifty calls a night, the description of a
checkout, the title a conversation is given, the note a long conversation is
compacted into, the draft the composer asks for. A call that needs no tools
is a turn with none and one round, and its transcript is the prompt, the
answer and what it cost. The kind of work chooses the model — the dream and
the ingest run on the `scan` model, the dream's overviews and reflections
on `synthesize`, sorting on `triage` — and the feature
that owns the work gates it; the `ask` feature gates only the person's own
chat. What this buys is that the person can open anything the agent did:
the activity table on the agent page and `teanode agent run list` show every
run, tagged by kind, and a dream's runs are found from its line in the dream
log. It also means the sorting run and the answering run have no single-call
fallback any more: a model that ends a turn in prose has not sorted the
message, and the job says so.

A job is queued inside the transaction that delivered the mail — the delivery
hook `Agent.OnMailboxDelivery` does nothing else. **No model is ever called
inside the SMTP transaction.** A provider being slow or down must never bounce
mail, and a job that waits is a job, not a failure.

## What the person sees

The drawer on every dashboard page, `teanode agent ask` and `teanode agent
chat` from a terminal, and — where the operator allows it — their own Telegram
or Discord bot carrying the same primary conversation. All of them watch the
same events (`docs/subsystems/streaming-and-instances.md`), so a turn started
in one is visible in the others as it runs.

## Where to read next

    the-ask-loop.md            a turn, round by round
    context.md                 what the model is actually sent
    providers-and-models.md    which model, at what price, under what budget
    memory.md                  what it remembers between conversations
    jobs-and-schedules.md      the work nobody is watching
    devices.md                 the person's own computer and browser tab
    streaming-and-instances.md how it all looks live, on more than one server
