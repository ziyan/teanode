# The calendar

A person here has a calendar. They see it in the dashboard, their phone and
their laptop keep in step with it over CalDAV, and invitations arrive and leave
as mail. This says how those fit together and which decisions are load-bearing.

Its sibling is `contacts.md`, and the two share a mount and a way of signing
in. Where they differ is said here rather than assumed.

## The pieces

`internal/calendar` knows the iCalendar format and nothing else. It parses an
event, writes one out, expands a recurrence into the times it happens,
describes a time zone, and builds the three things that go in the post: an
invitation, a cancellation and a reply.

`internal/db` keeps three tables. `calendar` is the collection; `calendar_object`
is one iCalendar file, which is usually one event; `calendar_occurrence` is when
those events actually happen.

`internal/dav` serves it, beside the address book, under `/dav`.

`internal/scheduling` reads the invitations that arrive as mail.

`internal/api/v1api/apigraph/calendar.go` and `calendar_invitation.go` are what
the dashboard talks to, and `web/src/pages/calendar.tsx` and
`web/src/components/invitationCard.tsx` are what a person sees.

## The file is the event

An event is the iCalendar text, not a set of columns. The columns beside it --
summary, location, when it starts -- are pulled out when it is written so that
a listing never has to parse iCalendar, and where the two disagree the text is
right.

This is what lets a property this server has never heard of survive a round
trip. Phones invent them freely: travel time, a conferencing link, a colour, an
alarm. Somebody correcting a title in a browser must not throw those away, so
the file that is already there is what gets edited.

## The encoder is the library's, and that is the difference from contacts

The address book writes its own vCards, because the vendored encoder destroys a
quoted parameter. The equivalent was measured here before any of this was
written, against the same adversarial cases, and the iCalendar encoder survives
all of them — a parameter in quotes, a colon inside one, a newline written into
one, an escaped semicolon.

So this package does not replace it. What it adds is line folding: RFC 5545
asks for lines of at most 75 octets and the library writes a value of any
length as one line.

Encoding is a fixed point but not the identity: one pass normalises the text
and every pass after it changes nothing. So what is stored is the result of
that first pass, the ETag is taken over those bytes, and a fetch returns them.

## When things happen is an index, and it is derived

`calendar_occurrence` holds a row per occurrence within a horizon. It is
rebuilt from the text whenever an object is written, in the same transaction,
so it can never describe a version that is no longer there. Anything in it that
disagrees with the text is the index being wrong.

It exists because the two questions asked most often — "what is on this week"
and "when is this person busy" — are about a window, and answering them from
the text means decoding every event in the calendar and expanding its rule.
That is work proportional to the calendar rather than to the window.

An event that repeats for ever cannot be indexed for ever, so the horizon is a
decision: two years ahead, a year behind, measured from now. Both doors into a
calendar — the dashboard and CalDAV — index over the same one, because two
doors that disagreed would give a calendar whose contents depended on which one
last touched it. The horizon lives in `calendar.Indexed`.

**And it is moved.** The horizon is set when an event is written, so a standing
meeting saved today simply stopped appearing two years from now — everywhere
the index is read, while the event itself was still there to fetch. A repeat
starting past the horizon was never indexed at all. The scheduler extends the
repeats that are running out, nearest horizon first, a few at a time; there is
no hurry, since what is being fixed is a year away.

An event that cannot be reached in full — a repeat fine enough to fill the cap
on how many occurrences one file may contribute — records the last moment
actually written down, and is left alone for an hour afterwards. Recording the
window's end instead was a plain untruth: the index stopped five months out
while the row claimed two years, so nothing ever extended it and the event
disappeared with nothing to show for it. And the cap is spent on what is ahead
rather than on what has already happened, because worked out from a year back
it filled with last spring and had nothing in it for today.

An event that cannot be extended at all is moved on anyway, as though it had been.
Skipping it left it exactly where the query looks first, so it came back every
thirty seconds for ever — and because the question is asked of the whole table
with no account in it, twenty such rows stopped re-indexing for every account
on the server.

Which ones need it is asked of `calendar_object.indexed_until` — the horizon
each was last worked out to — and not of its furthest occurrence. Those are
different questions, and the second one has no answer for a series that has
already finished: it has no occurrence in the window at all, so it looks like
it is running out for ever. Asked that way the worker rewrote the same twenty
rows every thirty seconds and never reached the events it existed to extend.

Expansion is bounded in the work it costs, not only in what it returns. Asking
the rule library for a window builds the whole list before handing it back, so
a cap on the result was no cap at all: `FREQ=SECONDLY` over the stretch this
server indexes is ninety million moments built in memory, and one message
carrying that rule was enough to take the server down — from any sender, with
no account. Occurrences are pulled one at a time now, so the bound is on what
is done.

## Zones a machine has never heard of

The library resolves a `TZID` with `time.LoadLocation` and ignores the
`VTIMEZONE` beside it. That works for `Europe/Berlin` and fails for everything
Microsoft writes — `W. Europe Standard Time`, `Pacific Standard Time` — which
is the commonest inbound invitation there is.

It failed quietly, which was the bad part: the moment came back as the zero
time, the event was stored starting in the year one, and it then appeared in no
window anybody ever asked about — not the calendar page, not the agent, not
free-busy, not a phone — while a fetch of the event itself still returned it.

The fix is to make the file say something the library can read, **once**,
before anything else looks at it — a Windows name becomes the IANA name it
means, everywhere in the file. Everything downstream is then the ordinary path,
and daylight saving, exceptions and end dates are the library's business again.

The first attempt worked around the library at each place a time was read
instead: it expanded recurrences in wall clock and put the offset back one
occurrence at a time. That looked right and was wrong in four ways at once. It
rescanned the zone on every step of every rule, so a file with ten thousand
observances and a per-second rule took 53 seconds inside a database
transaction. It took the observance's literal date rather than the rule beside
it, so the offset was an hour out for the few days a year those disagree. And
`EXDATE` and `UNTIL` are written as real instants, so neither lined up with a
wall-clock expansion — a cancelled occurrence came back, and the last of a
series went missing. Renaming the zone once makes all four disappear.

A rename happens only when the target name is free and the zone it names keeps
the same offsets the file says its zone keeps — compared at midwinter and
midsummer rather than at the event's own moment, because a file's observances
carry literal dates where the rule beside them says "the last Sunday", so the
two disagree by an hour for a few days a year and the real zone is the one that
is right. Without that check a stale table entry would silently move every
occurrence of every event in that zone, with nothing to show for it.

Several excluded or added dates on one line are split onto lines of their own
first. The format allows the list; the library reads a value as a single
moment, so one such line made a recurrence unreadable in any zone at all.

A zone nobody can name at all — no mapping and no match — has its times
rewritten as the instants they stand for, using the offsets the file itself
gives. Such a series does not follow its zone through a change of offset, but
nobody can say which zone it is, and it is far better than the event not
existing.

## Recurrence, and the three ways to get it wrong

Every one of them shows somebody a meeting that is not happening.

An event that does not recur happens once, at its own time. A recurring event's
occurrences are what its rule generates, which does **not** include its own
start unless the start satisfies the rule — an event beginning on a Tuesday
with "every Monday" first happens on the following Monday. And an occurrence
lasts as long as the first one did: it is the length that repeats, not the end.

The rule is text and the server takes any of it, so the editors only have to
build and read the parts a person can choose. The dashboard (`calendarRepeat.ts`)
and the iPhone app (`CalendarRepeat` in TeaNodeKit) each offer Custom: every N
days, weeks, months or years; chosen days of the week; in a month the day
number or the second Tuesday; and ending never, on a date or after some times.
Both are tested against one table of rules, read and written, so the two
cannot drift. `UNTIL` is written as the end of the chosen day in the event's
zone, as a UTC moment, and as a plain date for an all-day event. A rule with
anything the editors do not show (`BYSETPOS`, `BYMONTH`, several days of a
month) is described as far as it can be and kept exactly as it was unless the
person changes what the editor does show, so opening and saving never loses
what another program set.

## Time zones are written out, not named

An event anchored to a zone carries a `VTIMEZONE` describing it: the offsets
themselves and the moments they change, taken from this machine's zone
database. A name means nothing to a client that keeps its own table under
different names, and an offset alone makes "every Monday at ten" nine o'clock
for half the year.

The moments are written one by one rather than as a rule, because a rule would
have to be inferred and would be wrong the next time a government moved its
clocks.

Describing a zone stops where the zone database stops. Past the last change Go
reports the bounds of the final stretch as the moment asked about rather than
as nothing, which reads as "there is a change, and it is now" — and a loop that
takes that at face value never advances. `TestAZoneIsNotDescribedPastTheEndOfWhatIsKnown`
is there because that hung.

An all-day event is a date with no zone at all, so that a birthday does not
move a day for somebody reading it from further west.

A person marks an event private with `Fields.IsPrivate`, which writes
`CLASS:PRIVATE` (true) or removes the `CLASS` line (false, which also clears a
`CONFIDENTIAL` a phone wrote). Leaving it out leaves the line alone. The
dashboard, the TeaNode phone app, `calendar add --private` and the agent's `is_private`
argument all send `isPrivate` to `SaveCalendarEvent`, and an event the owner
reads carries `isPrivate`; what everybody else sees is decided in `Redact`.

## What CalDAV does and does not do

The layout is forced: the library decides what kind of resource a URL names by
counting path segments after its prefix.

    /dav/{userId}/                                    the principal
    /dav/{userId}/calendars/                          the home set
    /dav/{userId}/calendars/{calendarId}/             a calendar
    /dav/{userId}/calendars/{calendarId}/{id}.ics     an event

A fetch and every report are answered from the stored bytes rather than by
handing the decoded form back to the library's encoder. The reason is narrower
than it was for contacts — the encoder is faithful — but it still holds: it does
not fold, and what is stored is folded, so what it would write is neither the
length advertised nor the bytes the ETag was taken over.

The library has no server side for `sync-collection`, so it is answered
before the library sees the REPORT (below). Most clients keep in step by
listing the calendar and comparing ETags, and a deletion is discovered when an
href stops being listed. Nothing keeps tombstones.

Each calendar, and each address book on the contacts side, answers
`getctag` (Apple's calendar server namespace) with a tag that changes when any
object in it is added, changed or deleted: the object count and a digest of
the objects' names and ETags (`internal/dav/changetag.go`). A sync adapter
reads a collection again only when its tag moves, and some read nothing at all
without one. The library has no such property, so a PROPFIND answer is
rewritten to carry it.

A calendar also answers `sync-token` and `supported-report-set`, and the
`sync-collection` report (`internal/dav/sync_collection.go`), for the phones
that sync that way: an Android phone's calendar app asks each calendar for
only those two and reads nothing from one without them. The token is the
change tag. Nothing keeps tombstones, so the report cannot say what changed
since an older token: with no token it lists every event, with the current
one it lists nothing, and with any other it answers `valid-sync-token`, which
tells the client to start again from no token. Address books do not answer
`sync-collection` yet.

Free-busy has no server side either, so it is intercepted before the library
sees the REPORT — the same place and the same way `addressbook-query` is. It is
also the one report that answers with a calendar rather than with XML.

**How a phone finds any of it.** `/.well-known/caldav` redirects to the mount,
and a domain may publish `_caldavs._tcp` beside the address book's
`_carddavs._tcp`; the domain page advises both. On a deployment reached at a
port of its own these matter more than they look. Discovery from a bare name
goes to port 443, and whatever answers there is what the phone finds, which
on a home connection is as likely to be a router's administration page on a
certificate for another name entirely. Without the SRV record the phone does
not fail; it finds the wrong thing, and the person types the host and port by
hand instead.

## What makes somebody busy

Four judgements, and each is a way to tell somebody a time is taken when it is
free. Something marked transparent does not make its owner busy; one they
declined does not; a cancelled one does not; an all-day one does not, because a
birthday or "Ada is in Berlin this week" is something to know about rather than
an appointment, and counting it makes a whole week look unbookable.

Somebody else declining says nothing about whether the owner is going, which is
why the attendee has to be matched against the addresses of the mailbox the
client signed in with.

Getting any of these wrong is worse than having no free-busy at all: whoever is
arranging the meeting will believe it. Which is also why no answer here is ever
cut short. The occurrence index was read with a limit meant for events, and one
repeating file contributes thousands of those, so a long window came back
truncated — in order, so it was always the far end that went missing, and the
person was reported free for the twenty-two months nobody had looked at. A
window with more in it than this server will describe is now **refused, out
loud**, and the asker is told to narrow it.

## Invitations arriving

**A message has to be one this server trusts at all.** Proving where a message
came from is easy for anybody with a domain, so DMARC alone let a message that
went straight to Junk write its sender's chosen words into the calendar grid,
onto the phone and in front of the agent. What the spam filter failed, what
came through a mailing list, and what announces itself as bulk are not
invitations. `Auto-Submitted` is deliberately **not** on that list, however
much it looks like it belongs: an invitation is written by a program and says
so, so refusing on it would refuse nearly all of them. It is in the automatic
reply's ladder because answering a machine is how loops start, which is a
different question.

**One occurrence is one occurrence.** An organizer who moves next Tuesday's
standup sends a file containing only that Tuesday, carrying `RECURRENCE-ID`.
Stored as the whole event it replaced the standup with a single appointment and
every other week vanished — from the calendar, the phone, free-busy and
everything that reads the index — from an ordinary thing organizers do every
day. Such a file is merged beside the series it belongs to; a cancellation of
one occurrence becomes an `EXDATE` on the series rather than `STATUS:CANCELLED`
across all of it; and an answer about one occurrence is written on that
occurrence. The index knows about all of this: an override replaces the
occurrence it names, at whatever time it was moved to, and one that was called
off is not on at all.

**An answer can arrive after a later answer.** Mail is not ordered, and a copy
of an old message replays with its signature intact, so a "declined" was undone
by the "accepted" that came before it. Answers carry the moment the answering
program wrote them, kept beside the answer in a parameter of this server's own,
and an older one is ignored. The answer itself is one of the three the format
has — passed through as it came, a reply wrote arbitrary text into a field
every client reads as an enumeration.

Delivery notes the message and does no more. Working out whether one carries an
invitation means fetching it from storage and decoding it, and that inside the
SMTP transaction is a slow disk turning into mail this server refuses after
having accepted it.

So a row is written for every delivered message and most come to nothing; those
are swept up after a couple of days, because a row per message ever delivered
is a second copy of the mail table nobody reads.

**Every claim the file makes about who is speaking is checked against the
address the message came from**, which DMARC has proven is theirs to use. This
took two goes to get right. The first version compared the `ORGANIZER` line in
the arriving file against the `ORGANIZER` line in the stored one — which is the
sender marking their own homework, since both are written by whoever sent the
message. Anyone ever forwarded an invitation could copy the organizer's name
out of it and cancel the meeting for everybody.

So, in order:

**Speaking for somebody is not the same as being them.** An assistant may send for their
employer — that is what `SENT-BY` is for — but the file saying so is the
sender's own claim, and a claim is only worth what it is checked against.

This took four rounds to get right, and the first three failed the same way.
Written as "or the sender is the organizer of the arriving file", the check
asked whether the sender is who the sender says they are, which is always true.
Narrowed to "and the arriving file agrees with the held copy about whose event
it is", it still asked nothing: the held organizer's address is printed on the
invitation every guest received, so copying it in costs a forger nothing. Both
halves were the sender's to write.

The fourth answer was "the organizer's own domain, which DMARC proved". That
one lasted a round. A domain is an organization only where a domain *is* an
organization: at a free mail provider, where most people have their address,
"the same domain" is a billion strangers, so the largest population of
organizers anywhere would have been protected by nothing.

So **changing or calling off an event already held takes the organizer
themselves**, and nothing else. A delegate may still *ask* somebody to a new
meeting — `SENT-BY` within the organizer's domain is enough for that, and an
invitation is something its reader can decline — but an assistant cannot move
their employer's meeting by mail, and the refusal is visible: the invitation is
kept with its reason and the person's own copy stands.

The same field defeated the check beside it. An invitation naming the recipient
as the organizer, with no guests at all, satisfied "is this addressed to them"
— so a stranger could plant an event that appeared to have been called by the
person it was planted on. The organizer is only believed to be them when the
message came from them.

Every one of these fails **closed**. Written the other way round — "if it
parses, and it names an organizer, and that is not the sender" — the check let
two whole populations through: an event this server can no longer read, which
is exactly what tightening the parser creates, and an event with no organizer,
which is every appointment somebody made for themselves. Both were then
replaceable by anyone who knew the identifier, which every other guest on the
original invitation does.

- a message that did not prove where it came from is not an invitation;
- an assistant or a booking system may send for an organizer, which is what
  `SENT-BY` is for, but only from an address the message has proven;
- an invitation is acted on only when its organizer *is* the sender;
- an event already held may be changed only by the organizer it already names,
  again matched against the sender — otherwise anybody the file reached could
  rewrite the time and the title, with nothing kept to recover from;
- a request carrying a lower `SEQUENCE` than what is held is an older copy
  arriving late, and mail is not ordered;
- a cancellation is honoured only from the organizer the event names, and it
  marks the event rather than deleting it — being told a meeting is off is the
  useful part;
- an invitation that does not ask this person is not put in their calendar,
  and the ceiling on how much a calendar holds applies here as at the other two
  doors — otherwise any sender who passes DMARC can write unlimited events,
  with text of their choosing, in front of somebody;
- a reply changes what *the sender* said and nothing else. A reply carries
  attendee lines, and applying all of them let one message mark several other
  people as not coming. An answer from somebody the event does not invite is
  refused rather than added to the guest list.

## Invitations leaving

Everybody on the guest list is sent one, from an address of the person's own
mailbox — an organizer at an address this server does not receive is a meeting
whose replies go nowhere.

Only the people newly asked when nothing else changed, so that correcting a typo
in the notes does not put an invitation in five mailboxes; everybody when the
meeting really moved. An event with guests that has changed increments its
`SEQUENCE`, because recipients' programs match a new copy to the one they hold
by identifier and sequence and ignore one that does not look newer.

A reply carries the answer and not the event: one attendee line, the person
answering. Sending the guest list back tells everybody who accepted to everybody
who replies.

Deleting sends a cancellation, and only when this person is the one who called
the meeting: deleting an event somebody else organized is leaving it, not
cancelling it.

## Three doors, and the same calendar behind them

The dashboard, the command line and the agent reach the same API, and the rule
is that none of them can do something the others cannot. `teanode calendar
list|show|add|edit|remove|free|calendars|set` is the whole of it from a
terminal (and `share|shares|unshare|circle|circle-delete`, under Sharing below); for the
agent it is one tool, `calendar`, whose action is `agenda`, `free`,
`free_together`, `shares`, `share`, `unshare`, `add`, `edit`, `remove`,
`request`, `stop`, `set`, `circle` or `circle_delete`: the same abilities, under one name,
because a catalog with a name per verb is a catalog a model reads less
carefully.

Two things make the agent's set different from the other two.

**It has to be able to name an event.** The agenda gives every entry its
identifier, because an agenda nobody can act on is a reading of somebody's day
and nothing else — and "move my dentist appointment" is exactly what people
ask for.

**It is asked before anything leaves.** Putting something in one's own diary is
an ordinary write; the moment anybody else is going to be sent mail it is
*outward*, which is the class that stops and asks the person. That much a risk
can decide from the arguments alone. What it cannot see is whether the event
already has guests, so `edit` and `remove` look the event up first and
**refuse** to touch one with people on it until the call says, in as many
words, that they are to be told — and that call is then the outward one
the person is asked about. An agent following instructions it read in a message
cannot move a meeting and mail twelve people about it without the person
seeing the question.

Free-busy is one piece of code for all three (`calendar.FreeBusy` and
`calendar.Free`, beside each other on purpose). "When is this person busy" and
"when could they meet" are one question from two ends, and the terminal, the
agent and a colleague's phone must not be able to disagree about the answer.

## Sharing

Why it is shaped this way is in
`docs/decisions/20261016-a-calendar-is-shared-at-a-level.md`. This is how it
works.

**A calendar is shared at a level**, with one person or with a whole circle
(`calendar_share`, migration `0195_calendar_share.sql`). Sharing with a person
needs the two to share a circle; sharing with a circle needs the sharer to be in
it. Both are checked when the share is made, `FOR SHARE` on the circle
membership rows, so a person leaving at the same moment takes turns with the
share rather than racing it. Only a person's own calendar of events is shared:
the reminders list never is, and a circle's calendar already belongs to
everybody in the circle.

| level | the reader is given |
| --- | --- |
| `busy` | when the owner is busy, from `calendar.FreeBusy`, and nothing else |
| `titles` | the time, title and place of each event |
| `details` | the whole event, less its alarms (they belong to the owner's phone) |
| `edit` | the whole event, and may add, change and remove events |

**One place says what a person may do with a calendar:** `CalendarAccess` on the
transaction (`internal/db/database_calendar_share.go`). It answers the level
and whether the caller is the owner: the owner is `owner`, a member of the
circle a circle calendar belongs to is `edit`, and for another person's calendar
it is the highest of the direct share and the shares to circles the reader is
in. The lookup joins `circle_member` for the reader and for the calendar's
owner, so a share to a circle stops reaching a reader when the owner leaves that
circle, and a direct share stops when the two no longer share one, whether or
not any row has been deleted yet. It joins the owner's account too: the shares
of a disabled account reach nobody while it is off, and reach them again when it
is switched back on. And it needs `calendar:use` for the owner and for the
reader, as Location and Health do, so that taking the permission from a role
stops what that person kept from being read by others, and stops them reading
what others shared; the shares stay, and reach again when the role does. The
owner can still list the shares they made and end them without the permission
(`ListCalendarShares`, `UnshareCalendar`). A calendar shared at `busy` is listed
under its owner's name and not under its own title, which can say what is in it
(`calendarView`). Nothing compares a calendar's `UserID` with
the caller: a circle's calendar has none (`user_id` is NULL and `circle_id` set,
exactly one of them). The dashboard's API (`reachCalendar`), CalDAV
(`calendarAt`), the commands that write (`writableCalendar`) and the agent
(through the API) all ask it.

**Redaction happens in one place too.** `calendarfile.Redact` takes an event and a
level and returns what that reader may see; `ReadCalendarObject` and
`ReadCalendarObjects` on the transaction are the only functions that call it,
and every door that reads an event for somebody who is not its owner reads it
through them. The file is rewritten, not just the columns: a phone is given an
iCalendar file that has the repeat, the moved occurrences and the time zone, and
nothing else the level does not allow. The ETag is taken over what is given, so
the version a listing names is the version a fetch returns. An event its owner
marked private (`CLASS:PRIVATE` or `CONFIDENTIAL`, in any of the events of the
file) is busy to everybody else at every level, an editor included, and so is
a file this server cannot read. An editor who is shown such an event as busy is
refused when they try to change or remove it ("this event is private to its
owner"), over the command line, the tools, the API and CalDAV alike, since a
change from the busy copy would write it over the real event. A circle's
calendar has no owner, so its events are never redacted for its members. A redacted event carries
`X-TEANODE-BUSY:TRUE`, which is how the
dashboard tells "Busy" the label from an event somebody called Busy. The rule
that decides it, `calendar.IsPrivateClass`, sits beside the four judgments of
what makes somebody busy and changes nothing about whether the owner is busy:
their own free-busy is the same with or without it.

**Free-busy for a shared calendar is the owner's free-busy.**
`commands.BusyOccurrences` is the one function that decides which occurrences
make somebody busy; the owner's own CalDAV free-busy, a shared calendar's, the
dashboard's gray blocks (`ListCalendarEvents` at `busy`), and the free times of
several people (`ListCalendarFreeBusy`) all call it, with the owner's addresses,
so that none of them can disagree. `calendar.FreeByDay` turns busy times into the
stretches everybody is free, and both `teanode calendar free --with` and the
agent's `free_together` use it. Somebody who shared nothing is answered as not
shared, the same as an identifier that is nobody's, and a free time is never
offered with somebody left out.

**Writing.** Below `edit` a change is refused in words (the caller can see the
calendar, so they are told why). An event with guests is the owner's to change,
and a circle's calendar has no owner: an editor adding, changing or removing an
event that has guests, or giving one guests, is refused. The invitation would go
out from the wrong address, and the answers would come back to somebody who did
not ask. An invitation that arrives by mail only ever lands in the person's own
calendar of events: `EnsureCalendar` looks only at calendars with their
`user_id`, so it can never pick a circle's or a shared one.

**CalDAV.** The home set lists the person's calendars, each circle calendar
under its own name, and each calendar shared at `titles` or above as "<owner's
name>'s calendar", all at `/dav/{userId}/calendars/{calendarId}/`. A calendar
shared at `busy` is not listed: it has no events to show, and answers the
free-busy REPORT a phone asks of it. The library writes `current-user-privilege-set`
as read and write for every calendar, so a PROPFIND is taken in a buffer and the
write privilege is removed from the calendars the person may only read
(`internal/dav/privileges.go`), which makes a phone gray out the editing. That is
a courtesy: a PUT, DELETE or any other change to a calendar below `edit` is
refused with 403 before the library reads a byte of it, and again where the
event is kept.

**Leaving a circle.** `endSharesOutsideCircles` (`internal/db/database_circle.go`)
is called in the transaction that takes a person out of a circle, after the
member row is gone, so the shares do not come back if the two meet in another
circle later. For each person affected it calls `endCalendarSharesOutsideCircles`
(`internal/db/database_calendar_share.go`), which deletes the direct shares
between that person and anyone they no longer share a circle with, in both
directions, and their shares to circles they are no longer in, and the same
for pages and skills: `endPageSharesOutsideCircles` and
`endSkillSharesOutsideCircles`. A circle's calendar goes with the circle
(`ON DELETE CASCADE`).

**The surfaces.** Dashboard: the calendar page lists every calendar with a color,
the owner's picture, and a check to show or hide it (remembered in the browser
only). `ListCalendars` gives each calendar in a person's list a color none of the
others has while there are colors left (`spreadCalendarColors`: the person's own
calendars choose first, then the rest by identifier, each keeping the color its
identifier hashes to when that is free and otherwise taking the next free one),
so no two of a person's calendars look alike on either surface: the dashboard paints
each place (`colorIndex`) in its `calendar-tone-N`, the app in its own eight colors,
which leave out green because green is what can be pressed there; the app hashes the
identifier itself only when the server sent no place;
the agenda is in time order across every calendar shown, the day's all-day events
first; the toast after adding or saving an event names the calendar when it is a
circle's or somebody else's; busy blocks are gray and cannot be opened; events in a calendar shared
below `edit` open to be read; the Share button opens the panel for the person's
own calendar, and Find a time asks for the people who shared with them, a run of
days and the hours to offer, and lists when all of them are free from
`ListCalendarFreeBusy` (the same kind of sum as `calendar free --with`, in `freeTime.ts`, but with the days and hours in the browser's zone where the command line and the agent use the calendar's own); the circle page offers "Make a family calendar" (any kind may have
one; it says "shared calendar" for friends and colleagues). The app has the same
list, sharing screen, Find a time screen (in the calendars sheet, beside Share my
calendar) and read-only events, and offers once, as an invitation to a family or
colleagues is accepted, to share the calendar with them, as the Circles page
does. The command line: `teanode calendar
share|shares|unshare|circle|circle-delete`, `list --owner`, `free --with`. The agent's
`calendar` tool has the actions `agenda`, `free`, `free_together`, `shares`,
`share`, `unshare`, `add`, `edit`, `remove`, `request`, `stop`, `set`,
`circle` and `circle_delete`: `agenda` takes `owner` (a
username, or `everyone`) to read what others shared, `free_together` takes
`with` (usernames), `share` takes `with` (a username, which wins over a circle of the same name, or a circle by its id
or name; a name more than one circle has is refused with the ids and sizes of
the circles, the same words on the command line) and `share_level`, and `unshare` takes `share_id`. `share` is a grant, asked
about first; adding to a circle's calendar is the person's own change, and to another person's calendar shared at
`edit` it is outward. What the agent reads of other people's calendars it reads
as the person, at the level each was shared at, and only when the person has
given it their own calendar.

`request` takes `request_id` and looks a calendar change up after an uncertain
response, `stop` takes the same and stops one that has not completed (a change
that has is reported, never undone), `set` renames the person's own calendar or
changes how it is shown (`name`, `description`, `color`, `timezone`,
`week_start`; what it leaves out stays as it is; with `circle` it is a circle's
calendar, which only an admin of the circle can change), and `circle` takes a
circle by name or id and makes its calendar, for an admin. Those four are writes
or reads, none is outward or destructive. `circle_delete` takes a circle by name
or id and deletes its calendar, with every event in it, for everyone in the
circle; it is destructive, so the person is asked first. A person has one
calendar of events, so there is no action that makes another.

The calendar page's Rename button, the iPhone app's Rename action and
`teanode calendar set --name` all call `SaveCalendar`. A person has one calendar
of events and one reminders list, both made by the server, so there is no
operation that makes another calendar, and none of the surfaces offers to; the
only calendar that is made on request is a circle's own (`CreateCircleCalendar`).

**A circle's calendar is managed by the circle's admins.** `SaveCalendar` on a
circle's calendar (the Circles page's pencil beside its Calendar panel, the
calendars sheet in the TeaNode phone app, `teanode calendar set --calendar <id>`, the
tool's `set` with `circle`) and `DeleteCircleCalendar` (the trash can beside
it, the sheet's Delete the calendar, `teanode calendar circle-delete
<circle-id>`, the tool's `circle_delete`) refuse a member who is not an admin in
words, and a person outside the circle as not found. `requireManagedCalendar`
in `internal/calendar/commands` is the one place that says who may change how a
calendar is shown: its owner, or an admin of its circle. Deleting takes the
events with it by the foreign keys, writes an audit row for the calendar, and
leaves the circle free to make a new one.

## The reminders list beside it

Every person has one reminders list as well as one calendar. It is a
`calendar` row whose `calendar_kind` is `reminders` (the calendar's is
`events`), and each reminder is a `calendar_object` holding a `VTODO`. Storage
already had everything a reminder needs: the file kept as sent, its ETag, the
conditional writes, the limits and the agent's grant switch. A unique index
allows one list of each kind per person, and `EnsureCalendar` makes one the
first time any door asks for it, holding the person's row while it looks so
two first requests cannot make two.

The word is reminder everywhere this program chooses a name. `VTODO`, `DUE`
and `COMPLETED` are the standard's and stay as written; the agent's `todo`
tool is a conversation's own task list and nothing to do with this.

**Each collection holds one kind of thing.** A phone learns what a collection
takes from its supported component set, which is `VEVENT` for the calendar and
`VTODO` for the list, and it is how the Reminders app on a phone finds
somewhere to put a reminder at all. A put of the wrong kind is refused with
403, so an event can never sit unseen in the list or a reminder in the
calendar. Reports filter on the kind the collection holds, and a time range
matches a reminder by when it is due; one with no due date matches every
range, as the standard asks.

**Due on a day is not due at midnight.** A reminder due on a day is read at
midnight UTC of that day and shown as that day wherever the reader is; only a
reminder due at a time moves with the zone.

**Places that meant the events calendar ask for it by kind.** The command
line, the dashboard, the agent's calendar tool and invitations arriving by mail
used to take the first calendar listed, which was the events calendar only
because it was the older one.

The same three doors reach it: `teanode reminder list|add|edit|done|reopen|remove`,
the Reminders tab on the calendar page, and the agent's `reminder` tool, which
refuses unless the person has granted the list to their agent. All three call
`ListReminders`, `SaveReminder`, `SetReminderDone` and `DeleteReminder`, and
all of them write through `calendar.BuildReminder`, which edits the file that
is already there so an alarm or a list colour a phone put on it survives.

## Things that will catch you

**The trailing slash.** The router uses `StrictSlash(true)`, which answers a
collection asked for without its slash with a redirect — and an HTTP client
turns a redirect into a `GET`, so a `PROPFIND` arrives as a `GET` and is
refused. The whole mount is one route with the boundary checked in Go, and
there is a test that fails if anybody makes it redirectable.

Which leaves the slash to be added here instead, and for a while it was not.
The library computes what kind of resource a path names by counting segments
but then compares the path against its own idea of the address, which ends in a
slash — so a slashless home set matched nothing and came back `207` with an
empty list. A client synchronizing reads that as every calendar in the account
having just been deleted. The test that covered the URL checked the status code
and not the body, so it passed throughout. A collection's address now gets its
slash before anything looks at it, and a file's address with one is a `404`.

**A version check is only as good as the row it was read from.** `If-Match` was
read outside any lock, so two devices holding the same version were both told
it was still theirs and both wrote — the check that exists to stop one device
overwriting another silently permitted it. Both the calendar and the address
book read the row `FOR UPDATE` before deciding.

**A filter that matches nothing is not the same as no filter.** Both were a nil
filter inside, and the caller read nil as "no filter", so a query for the
to-dos this server does not keep answered with every event in the calendar —
and a client asking for to-dos and events together had its time range thrown
away with the to-do filter. The property conditions in a query were read off
the wire and then never applied, which told a client using one as its only
filter that everything matched. Both are now carried out, the way the address
book already carried out its own.

**Each collection has its own permission.** `contacts:use` for the address
books, `calendar:use` for the calendars, chosen from the path. Checking only
the first meant an operator who took `calendar:use` away from a role took it
from the dashboard and the agent and not from the phones. The principal
advertises only the home sets the account may actually reach, because telling a
phone about a collection it is then refused sends it round a loop.

**The file name is the client's.** It is unique only within one collection, and
it is wide: a phone names a file after its UID, which is a 36-character UUID.

**The library version.** The WebDAV library asks for a 2024 revision of the
iCalendar library whose `RecurrenceSet` reads the exception dates where it means
to read the added ones, so `RDATE` is silently dropped. It is pinned past that,
and `TestADateAddedByHandHappens` is the only test that notices.
