# Memory: a graph the agent writes, and reads back

What the agent keeps between conversations, how it gets there without
anybody asking it to, and what happens to it while nobody is watching.

`internal/agent/graph.go`, `recall.go`, `decay.go`,
`duplicate.go`, `ingest.go`, `digest.go`;
`internal/memoryjobs/remember.go`, `dream.go`, `dream_stages.go`;
`internal/agent/tools/memory/`; `internal/db/database_graph.go`,
`database_knowledge.go`, `database_dream.go`, `database_revision.go`,
`database_vector.go`; `internal/computer/scan.go`.

The flat list of memories this replaced is gone. What it held was moved
onto the graph the first time the graph was touched, and the API keeps
the old queries for one release.

## Nothing is cut

What a source holds is kept whole: a file of any size up to the one a
computer sends at all (32 MiB, above which it is refused whole, with the
reason on the source's page), every page of a scan, a commit with all it
says, a message however long. What the agent writes (a fact, its quote,
a page's opening and overview, a lesson) is stored whole too. A model is
often shown only part of something, because a prompt has a size: a page's
first sixty facts, a recalled passage, the top of the index, a long
document a part at a time. Wherever it is, the text it sees says so, how
much more there is, and the call that reads the rest ("… (more: memory
get people/alice-chen)", "15 more facts after #60; get again with from:
61"). A silent cut was a fact the agent could never learn and never knew
it was missing.

## The shape of it

Four things, and everything else is built from them.

**A page** is something the person's life has a name for: a person, a
project, an organization, a place, a thing, a topic, a stretch of time.
It lives at a path — `people/alice-chen`, `projects/portal`,
`time/2026/09` — and the path is its address everywhere: in the prompt,
in a citation, in the dashboard's URL, on the command line. Every page
has a one-paragraph summary, which is what the page is *about*.

**A fact** is one sentence on a page, numbered. `people/alice-chen#3` is
the third thing the agent knows about Alice, and that is how the agent
cites it in a conversation and how the person finds it again. Numbers are
never reused: a page keeps a high-water mark, so striking #3 does not
hand that number to the next thing written. A sentence filed under the
wrong name is moved rather than rewritten — the memory tool's `move` with
a number, `teanode agent memory move --number 3 people/alice-chen
projects/portal`, the `MoveAgentFact` mutation — which keeps the words it
came from and the day it was learned, and gives it a new number on the
page it lands on. A sentence that says the wrong thing is corrected where
it stands for the same reasons — the memory tool's `note` with a number,
`teanode agent memory note --number 3 people/alice-chen "..."`, the
`SaveAgentFact` mutation with one — and keeps its number too, so whatever
cited it still points at it.

A fact carries two dates, because they answer different questions:
`happened_at` is when it was true and `created_at` is when the agent
learned it. "They moved to Rivermouth" happened in 2019 and was learned last
Tuesday, and a question about 2019 wants the first.

It also carries its evidence: the words it came from, with what they came
from — a conversation, a message, a document. A sentence with a quote
behind it can be checked; one without cannot, and the dashboard says
which is which.

The evidence is checked where the fact is written, against what the run
actually showed the model. A quote that does not occur in the shown text
is dropped and the fact is marked inferred at half confidence, and the
Knowledge page says "quote not found" beside it; a citation of something
the run never showed loses its evidence altogether. Both the dream's
reading and the after-conversation writer count how often this happened
on their own rows, so a model that paraphrases where it should quote is
visible as a number rather than as a graph full of confident fiction.

**An edge** joins two pages and says how. Not "related": `works_on`,
`member_of`, `knows`, `owns`, `uses`, `located_in`, `decided_in`,
`about`, `part_of`, and `depends_on`, which is read from a checkout's
build files when its profile is filed and which the nightly walk never
guesses. Each relation knows how to say itself in both
directions — the edge from Alice to Portal reads "works on" from her page
and "is worked on by" from the project's — and an edge may carry a
sentence of its own ("led the controls work until 2025"). An edge nothing
has touched in a long time is said in the past tense, which is the
smallest honest way to show that it may no longer be true.

An edge is also either **stated** or **proposed**. Stated is everything
somebody said — the person in the Link dialog, the model through its
memory tool, the ingest reading a checkout's README — and is the default.
Proposed is the one thing nobody said: a link the generative half of the
night guessed from a walk across the graph. A proposed edge reads as
"perhaps related to X (the agent's guess)" wherever it is written out and
is drawn dashed in the explorers. Nothing promotes it on its own: making
the same link yourself states it, and unlinking drops it.

The guesses made before the distinction existed were not lost with it.
Migration 0088 finds them from what a walk leaves behind — its own
evidence, a `linked` revision in the page's history whose actor is the
dream, and the `linked` proposal the night wrote on its own row — and
marks those proposed. A link any other actor also made stays stated, and
so does one none of the three recognizes: a guess left stated reads as it
always did, while a stated link called a guess drops out of the index and
starts hedging, which is the expensive way to be wrong.

Which commits are **yours** is decided by matching the commit author
against the addresses on the card you marked as yourself, so that card is
what makes a career timeline possible at all. A source that finds commits
by nobody it recognizes keeps those addresses and says so, rather than
quietly attributing none of your work to you. Each span is filed as one
event on `self/work`, a page of its own, so a person with a hundred
checkouts does not get a hundred lines on the page that says who they are.

The first edges come from git, with no model involved: a repository the
person committed to becomes `self works_on <project>`, with the commit
span as its sentence. That matters more than it looks — until something
draws the first edges the graph is a list of pages, and the half of the
dream that looks for connections has nothing to look at.

That same match decides what is read at all. A person who points a source
at the folder they keep their checkouts in is pointing it at other
people's work as much as their own, and a first pass used to index every
line of it — in a single source of tens of thousands of files, more than
half were under a handful of checkouts nobody there had ever committed to.
So a checkout whose history holds too few of the person's commits to be
their work is kept to its **profile**: the page still says what it is,
what its readme calls it, where it lives and what its newest tag is, so
"what was that thing I cloned" still has an answer. What stops is reading
the source line by line.

How few is too few is a share of the history and not a single commit. The
bar was one commit at first, and one commit is a visit: the same tree that
the rule cleared of the checkouts nobody had touched went on reading a
whole kernel on the strength of one drive-by fix. A checkout needs **two
commits of the person's own, or a fiftieth of its log, whichever is more,
up to twenty-five** — past twenty-five the length of the log stops
mattering, because somebody on a large team owns their monorepo at half a
percent of its history. The bar is never more than the history itself, so
a project initialized and committed once is theirs. A source may say
otherwise with `specification.ownCommitsAtLeast`, or `teanode agent
knowledge set <source> --own-commits-at-least`, which is that number flat,
with no share added to it: one there is the old rule, any commit at all.

The device decides it, because a file that is not going to be filed should
not be read, hashed and sent first, and the server says who the person is
on every request, because that lives on their card and changes there.
Nothing here is a list of project or directory names: such a list can only
hold the cases somebody thought of. Not knowing keeps the files — no
addresses, a checkout git cannot read, a checkout with no commits — and a
source that wants a dependency's source read says so with
`specification.readEveryCheckout`. How many checkouts were kept to their
profile, and how many files that was, is on the source wherever the
source is shown.

Checkouts nest, and every one of them is found. A build tool that clones
what it depends on into the project, or a folder of checkouts kept inside
one, leaves a checkout inside another checkout's working tree; the walk
used to stop at the outer one, so a source whose tree held hundreds of
further checkouts — the person's own working code — indexed two files. A checkout's files still come from its own `git ls-files`, which
is the whole of what it offers, and the walk goes on past it to find the
checkouts below. The checkout nearest above a file is the one that
decides whose work it is, so a dependency cloned into a project of yours
is kept to its profile, and a project of yours inside somebody else's
checkout is read.

The history is read the same way. A commit is a document like a file —
its subject and body, who wrote it and when, and what it touched — and it
is the only kind that carries an author, so without commits the graph has
no answer to who wrote a piece of code. They used to be offered only by a
pass that reached the end of the tree in a single page and only out of
whatever room that page had left over, and only from a root that was
itself a checkout: a folder of checkouts is neither, and a source of half a
million documents could hold not one commit. They then followed the files in
the same sequence of pages, which on a real tree is the same as never: forty
pages and thousands of files into one, the cursor was still inside a single
checkout's source and no commit had been offered. A fixed share
of every page — one entry in eight, taken before the page's files,
because a page of source leaves no room after them — is now the
history's, so a night that stops part way through a tree stops with the
authorship map already in it. It comes from every checkout in the tree
that is the person's own work, the rule above keeping somebody else's
history out as it keeps their files out. What one pass carries is bounded
and shared out among those checkouts, each newest first: a tree of a
hundred or more checkouts holds hundreds of thousands of commits, and read
all at once
that is a graph and an embedding bill nobody asked for. The bound is two
thousand a pass unless the source says otherwise —
`specification.commitsPerPass`, or `teanode agent knowledge set <source>
--commits-per-pass` — so a history fills at a pace somebody chose. A
commit the graph already holds is offered again on every pass with its
text left out, for the same reason a profile goes on the last page: what
a finished pass was not shown is swept as gone.

Reading a commit is where its author becomes a person. The reading is
shown each item's heading — its title, who wrote it after `by`, and its
date — and told outright that the author earns a page under `people/` and
a `works_on` link to what they worked on, since one commit is evidence
enough that they wrote it. That used to be left to the model's judgement,
against an instruction to leave out any link it would not defend, and the
judgement went the other way: over three hours it read a couple of thousand
commits, filed a hundred or so facts from them and drew two links, while
well over a hundred distinct authors sat in document metadata against a few
dozen people in the graph. Expect well over a
hundred pages, most of them a line or two, and a contact card each, since
a page about a person is somebody the address book should know. An author
whose name reads as something that runs rather than as somebody who types
— a bot, a build account, a word with a number stuck on the end of it —
gets neither, by a rule the reading applies to the name rather than by a
list of accounts somebody has to keep up to date. A batch of twenty items
may file ten facts at the least rather than five, because five between
them left the people and the projects competing for the same five, which
is a bar on the pages by another name, and more as the text it read grows.

Their own commits land on `self`, as a fact filed under their own name
does. The two are routed the same way on purpose: a link names the page
its fact asked for, the fact does not always end up at the path it asked
for, and a link whose end was looked up literally found nothing and was
dropped without a word — which on a person's own checkouts is most of the
authorship map, because most of what is in them was written by them.

What the tree holds is worked out once a pass, on its first page, and
lent to every page after it. It used to be worked out for each page of
256 entries: the walk, and then `git ls-files`, `git status`, and a whole
`git log` for the authors of every checkout met on the way. On a tree of a
thousand checkouts that was twelve seconds of git before a file had been
read, on each of the hundreds of pages a pass takes — more of the night
than the reading. So a pass now sees the tree as it was when the pass
began. A file written while a pass is running waits for the next pass,
which on a source with more to read is twenty seconds away; in exchange a
pass offers one set of documents rather than a different one on every
page, which is what the sweep that follows a finished pass assumes.

**A document** is something read from somewhere else: a file in a
checkout, a commit, a chat thread, a note, a message. Documents are not
facts; they are what facts get made out of, and they live beside the
graph with their passages and their vectors.

A pass that reaches the end of a computer's tree deletes the documents it
did not see (`DeleteAgentDocumentsUnseen`): what is removed on the
computer leaves the agent's memory after at least 72 hours and the next
completed pass. Asking to sync a source now makes its next new pass exact,
so missing documents leave at its end. An unfinished exact pass keeps one
more exact pass; incomplete passes delete nothing.
A source type can say otherwise for a listing, with `gone: keep`. Its
documents are marked (`is_kept_when_gone`). The first page of each pass
says which containers it listed (`keptContainers`). A marked document
whose container is absent is marked gone (`is_container_gone`, written
only when that changes), and the sweep leaves it. This is
how a coding assistant's conversations outlive their session files, which
the assistant deletes by itself after a while. Only a container that is
gone is kept: a listed container that no longer gives a document (a
session the source's `exclude` setting now matches) loses it as before,
removing the source forgets everything it read, and a computer that lists
none of them (a source moved to another computer, or a rebuilt cache
there) keeps them all. The mark is only ever set, so a computer running an
older program cannot take it back. A pass whose first page was read by an
older server never said which containers are gone, so its sweep keeps every
marked document (`passMarksGone` in the cursor says the pass is this
server's).

## What every prompt carries

The top of the graph: the most important pages, each as one line, in a
fixed order. Importance is recomputed by a dream and nowhere
else, on purpose — a list reordered by every read is a prompt prefix that
is never a cache hit.

The agent reaches for a page by path, searches by words or by meaning,
and writes with the same tool. Because the path is the address, the model
can say `projects/portal#2` in a sentence and the person can click it.

## Writing, without being asked

The first version of this asked the model to write memory during a turn.
Over 456 turns on a real server it wrote two, both tests. A model given a
task and a memory tool does the task.

So writing is not in the turn. A job (`remember.go`) runs after a
conversation goes quiet, reads what was said, and files what it taught:
pages made or found, facts added with their quotes, links drawn. It knows
where it got to (`agent_conversation.remembered_through`), so it never
reads the same exchange twice and never misses one. A run reads sixty
messages, the oldest sixty, and moves the mark to the last one it was
actually given; where more are waiting it puts itself straight back in
the queue rather than waiting to be noticed again, so a conversation
somebody left running for a week drains sixty at a time. The mark is a
promise that everything behind it has been read, and it was not one: the
run kept the *newest* sixty and moved the mark to the end of the whole
list, so a backlog of two hundred had its first hundred and forty marked
filed unread, and nothing ever came back for them.

A window lands whole or not at all. The reading and the embeddings happen
first — they are calls to another service and have no business holding a
database connection — and then the facts, the links, the strikes that
supersede what they replace, and the mark itself are one transaction.
That was the second way the mark lied. A fact whose write failed was
logged and stepped over while the run reported success, so the mark moved
past the whole window and those messages were never read again; and the
strikes ran afterwards, in transactions of their own, so a page could end
up with its old line struck and nothing standing in its place. Now a
failure leaves the graph and the mark exactly as they were and the job
comes round again. The one thing that can outlive a failed window is a
page opened with no facts on it, which the nightly pass takes away after
two days.

The same job's shape does the reading of sources: `ingest.go` asks an
attached computer for a page of a scan, files the documents, and the
dream turns them into facts. A document a full pass no longer reports is
removed with its passages; a document the source still holds but could
not read is kept. The hashes of everything a source holds go to the daemon once a pass,
under the pass's name, and every later page names the pass instead of
carrying them: for a source of four hundred thousand documents the map is
fifty megabytes, and sending it with every page of two hundred and fifty
entries was most of what a page cost. A daemon restarted mid-pass no
longer holds the map, says so, and is sent it again.

A source is stopped by pausing it, from any of the three surfaces — the
dashboard, `teanode agent knowledge pause`, and the agent's own knowledge
tool — which only clears `enabled`, so every document and passage stays
and resuming carries on from where the last pass got to. Removing a
source is the other thing, and it takes what it found with it: a first
pass over a checkout or a chat archive is hours of reading and the
embeddings that went with it, and there is no way to get them back except
to pay for them again.

The API, command line and knowledge tool select a source by identifier or
name. An exact name wins; a spelling that matches only without case is used
when it names one source. When several sources match that way, the answer
lists their names, kinds and identifiers and changes nothing. A name given
by a person or the assistant cannot duplicate another source, even with
different case. Sources named by the server take the next free name, such
as `Riverbank (2)`, when their ordinary name is already used. Existing
sources with duplicate names can still be updated without a rename.

## A chat with other people as a source

A member of a chat (`conversations.md`, Chats) can let their agent remember it:
`SetChatAgentReading`, the switch in the chat's members panel, or `teanode
agent conversation remember ID on`. That makes the chat a source of kind `chat`
(`specification.chatId`), which only that switch makes. It reads from the time
the switch was turned on, so neither what was said before nor what is said while
it is off is read: the source's cursor (`chatReadThrough`) starts at the newest
message there is. A pass files what was said since as one document for each
day's run of messages, of kind `chat`, marked private, and the dream reads it
like any other chat. Turning the switch off, or leaving the chat, switches the
source off at once; what was learned stays and the Knowledge page still shows the
chat as the evidence of those facts. Every member can see which agents remember
the chat they are in.

## Sources that are scripts

Most of what a person knows is not in a shape this program has a reader
for. It is in a drive, a wiki, a tracker, a mailbox behind a command line
tool, an export somebody downloaded once. So there is one shape that is
not a reader: a `records` source is a folder on an attached computer
holding files of JSON lines, one record a line, each saying what it is
(`kind`), when it happened (`at`), who wrote it (`author`) and what it
says (`text`). A document-kind record is one document; `chat`-kind
records are grouped into threads and windows by the same grouping every
chat goes through. The daemon reads every `.jsonl` and `.ndjson` under
the folder, in sorted path order, skipping dot-names, so a script may
keep its state and its downloads beside the records. A document's
external id is `<file path>#<record id>`, which is why a script that
keeps its ids keeps its documents.

A record may also name the files it came with, in an `attachments` list of
`{"path", "name", "contentType", "text"}` — a picture pasted into a
thread, a document sent with a message. The path is relative to the
records folder unless it is absolute. Each attachment becomes a
document of its own, of kind `attachment`, identified by the hash of its
bytes rather than by where it sits, so the same screenshot pasted into
four threads is one document. The daemon hashes and measures it, the
server asks for its bytes with the `blob` action and keeps them in object
storage under that hash. A file larger than the limit the source runs
under (`computer.DefaultMaxAttachmentBytes`, 25 MB, or the source's own) is
named on the source's page as passed over and never uploaded.

`text` is what the file says, where the script already knows. A file that
arrives with text is a document like any other — chunked, embedded,
searchable the same night — and is never offered to a night to be read by
a model; its bytes are still fetched and kept, because the original is
what somebody opens later. Where the script says nothing, the daemon
reads the file itself if anything on that machine can: a PDF through
`pdftotext`, an office document or a spreadsheet through `soffice`, and a
file that is simply UTF-8 text as itself. Text of any length is sent
whole, the same as a large file in a tree, and the server chunks and
indexes all of it. A PDF with no text layer has every page read with
`tesseract`; one whose pages cannot all be read in one pass is held back
with the reason, and a later pass carries on from the pages already read,
so a scan is never filed with only some of its pages. Text carrying something that looks like a
credential is not sent at all, though the bytes still are. Only what
nothing there can read — a picture, a video, a sound file — arrives with
no text, and that is what a later night opens with a model.

That night's work is in two steps, and both are in
`internal/agent/dream_attachment.go` and `internal/memoryjobs/dream_attachment.go`. First it is shown what is free to
know about a batch of these files — the name, the size, the kind of file,
the channel and thread, and the words of the message each arrived with —
and asked which are worth opening, because there are tens of thousands of
them and describing one costs money. A screenshot in a thread about
something going wrong is worth opening; an avatar, a logo, a signature
image or a meme is not. What it passes over carries the reason on its row,
in words, and is never asked about again; nothing is deleted, so a person
who disagrees can read why and put it back. Then what it chose is fetched
out of the store and sent to the scan model as a picture, with a prompt
asking for what the picture shows and for any text in it read out word for
word rather than summarised. What comes back becomes the document's text
through the ordinary path, so from there the passages, the vectors, the
reading that turns documents into facts and the evidence a fact quotes all
work unchanged, and the source's page says how many files are waiting for
a decision, how many the agent declined and how many it read.

Only a picture is opened, and only one small enough to be worth sending:
anything else is passed over with its reason, the same way. Both steps
come off the night's allowance like every other call it makes, so a night
that has spent its share stops asking and the rest waits for tomorrow.

The picture can be looked at again, in the conversation. Recall carries
text into a turn, so a fact read out of a screenshot arrives as the
sentence the night wrote about it, which answers nothing the night did not
happen to write down — and there is no going back for the rest. The memory
tool's `look` goes back for it: given a page and a fact's number, or a
file's document identifier, it fetches the bytes out of the store and puts
them in the turn the way a person's own attachment is put there, so the
agent answers from the picture. It is a read, so a run held to reading may
use it; it costs what the night's look costs, bounded by the same number
of bytes, and a file with nothing kept, one that is not a picture, or one
too large says so in plain words rather than failing.

A person sees the same evidence in the drawer. An assistant's line carries
text and nothing else — only a person's own message may carry a file — so
the model is never taught to attach anything. It already cites what it
used, as `work/mcx#3`, and the drawer reads those citations back: each
resolves to its fact and from there to the file behind it, and where that
file is a picture this server still holds, the picture is drawn under the
message, with the thread and channel it was posted in. A file that is not
a picture is its name, to open. Nothing the model does changes, and it
works for every citation already written.

Two kinds of script fill such a folder, and which one to write is
decided by where the records are.

An executable named `refresh` in the folder's root is run at the start of
every pass, before the folder is read, and writes the records. That is
the shape for records that have to be fetched: a tool asked for what
changed, an API paged through. Its output goes to `.refresh.log` in the
folder, truncated each run; a non-zero exit or a timeout fails the pass
with the last lines of its standard error on the source's page, so a
source whose token expired says so rather than quietly holding last
month's documents.

An executable named `records` in the folder's root is the other shape,
and it writes nothing. Run with no argument it prints the names of its
files, one a line, in the style of real ones
(`posts/team/backend.jsonl`); run with one of those names it prints that
file's records on standard output. The names are files that never exist.
Everything past the parser is the same code either way, so a virtual file
files the same documents, under the same ids, with the same hashes, in
the same order as a real file of that name — which is what lets a source
stop copying an archive and start reading it in place without a single
document being filed again. It is read one name at a time, as the pages
ask for them, and a name that cannot be printed is reported as that
file's failure the way an unreadable file is. A folder with a `records`
script needs no `refresh`.

Both run only on the first page of a pass — later pages are the same pass
still being read, and a script run again under them would move the ground
the cursor stands on — as the person, with the folder as the working
directory, in their own environment, with thirty minutes (the server
waits thirty-five for that first page). Each must be a regular file, not
a symlink, executable by its owner and owned by that account: a scan is
the one thing this program does with nobody watching, so what runs is
what the person put there, not something another account left.

The agent writes these scripts. The knowledge tool's `shape` action is
the record shape and both contracts in words, and asked to index an
archive that is already on the computer it is told to write a `records`
script over the files rather than a `refresh` that copies them. It is
also told to do on that machine whatever the machine can already do — a
frame out of a video, a picture shrunk to what a reader needs, a text
recogniser over a scan, a sheet converted to comma-separated text — and
to put the result in `text`, because anything the computer can read for
nothing is better read there than paid for later.

## Not making the same page twice

A graph's real failure is not forgetting; it is fragmenting — "Portal",
"the portal", `projects/portal` and `work/portal` as four pages that each
know a quarter of it.

So every writer goes through one resolver (`duplicate.go`), which looks
for an existing page three ways before making one: by path; by name or
alias among the pages under the same parent; and by meaning, above 0.94
cosine, with the kind matching. Above that floor two pages of the same
kind under the same parent are the same thing often enough that merging
is right and rare enough that a mistake is visible.

The kind has to match because "Alice Chen the person" and "Alice Chen the
project she named after herself" are two pages, however close the words.

## Decay: what surfaces, and what stops surfacing

A fact is not equally true for ever, and the ones that stop being true do
not announce it.

Each kind of fact ages at its own rate: a status ("they are on parental
leave") halves in ninety days, an event in a year, a how-to in three, and
a preference or a decision does not decay at all — those are asked for by
name and a stale one is still what the person said. Nothing decays to
nothing: the floor is 0.15, so an old fact can still be found, it just
stops arriving uninvited.

Ageing is from `happened_at` where it is known, because a fact learned
today about 2019 is a 2019 fact. Use lifts it back up. An inferred fact
starts at 0.85 of a stated one.

Pages and edges decay the same way, with periods and pinned pages exempt:
a page about September 2026 does not become less true in October.

A link's weight fades by elapsed time, not by how often the night ran. The
agent keeps a watermark, `decayed_at`, of when the fade was last
accounted for; each pass fades what nothing touched by how long it has
been since then (half after thirty days, never below a floor in one pass)
and strengthens what was used together over the same real interval. The
first pass writes the watermark and fades nothing. This used to be a
fixed fifth a night, which was right only while a night ran once a day:
bootstrapping runs one every few minutes, and a day of it left every
untouched link at the floor.

## What happens in a dream

A dream is one run of the agent over its own graph, and not only at
night: it runs when the person has been quiet for half an hour, inside
the hours they set for it, at most once every six hours. It has no share of the
day of its own: it is bounded by the person's daily limit like everything else,
less what the day has already spent in conversation and in earlier nights, read
back from the usage rows. A call claims
an estimate against the allowance before it is made and corrects it with what
it really cost afterwards, because the reading runs several batches at once and
a check with nothing claimed answers all of them the same. Nothing it
learned is deleted: a
fact it decides against goes dormant, behind the one that replaced it
where there is one, and a page it retires leaves the index and stays. The
only thing it removes is a page that never said anything at all.

Every call a dream makes to a model is a turn of the conversation loop
(`docs/subsystems/the-ask-loop.md`), in a run conversation of its own,
tagged with the dream's job: a batch of documents read, a month written up,
a page divided, a walk judged. A call that has to decide where something
goes — the reading, and the filing of orphans — is given every tool the
person has, their attached computer among them, so it can look a page up,
read a document whole, or find a file and run something over it before it
answers; the owner accepted the risk that carries for a run nobody is
watching. A call that answers from its prompt is given none, and stays
read-only. Nobody is there to confirm anything, so a call that would raise
a confirmation card — anything destructive, anything that leaves the
server — is refused, and the night is asked to say what it would have
done. What it changes in the graph it still changes through the object it
ends with, which the code files with its evidence: not a permission it
lacks, but the only filing that keeps a fact attached to its source and a
move a proposal. That one is enforced rather than asked for. The `memory`
and `knowledge` tools are the two the night may only look in: `get`,
`search`, `index`, `history`, `read`, `sources` and `shape` go through,
and a call that would change something — `note`, `page`, `link`, `move`,
`merge`, `forget`, adding or syncing a source — comes back refused,
telling the model to say the change in the object it ends with. Each call
is judged as it is made (`AskSettings.ReadOnlyTools`), so the half that
reads is kept rather than the tools being taken away.
A call of the night has no limit on how many times it goes back to the model:
it answers when it has what it needs, and a run that reads and then answers is
told to answer once its history fills.
The dream log's Open
button on the agent page shows that dream's runs in the activity table, and
`teanode agent dream runs <id>` lists them for `teanode agent run show`.

**Look for ideas.** Before the reading, and at most once in twenty
hours, one call looks through the person's recent mail, calendar and
memory for work the agent could take off their hands. It ends with its
ideas in an object, like every other call of the dream, and the code puts
each through `ProposeIdea`, the function behind the `idea` tool's propose,
so a dream's idea passes the same checks as one proposed in conversation:
the tools it needs, evidence that resolves, not a repeat, and a model's
judgment that it promises nothing its tools cannot do. The run's title
says what came of it ("Looked for ideas: kept 2 of 3; refused: ..."), and
that run is also how the next dream knows when the agent last looked.
It comes first because a dream working through a backlog spends its whole
share on the reading, and placed after it the look for ideas never ran; it
is the one call let past a spent share, stopped only by a provider that
will not bill the account. It does not run while the Suggestions switch is off.

**Read what arrived.** Documents, by priority rather than by order: what
the person wrote, then what they took part in, then the rest, newest
first, and a chat archive only where the person was in the thread: a
thread they took part in, of two posts or more, is read before
anything else, and a thread they were not in is never read on its own —
it is searched when a question needs it. A quarter of a million other
people's threads is a great deal of reading and none of the person's
business. Nothing is read coarsely any more: titles instead
of contents made pages and no facts — after the pass over what an older build wrote, which asks no
model and runs first so a long reading cannot crowd it out — and among files, the ones written to be read (a readme, a note,
a document) before source code. A checkout is mostly code, and code says
almost nothing about the person: a dream that read four hundred files of
Go once filed two facts, with a hundred thousand more behind them. The code
stays indexed for search and is read last. Each document is read whole:
a call holds as many as fit in about forty thousand characters, twenty at
most, and one longer than that is read in parts of that size, in order,
each told which part it is, and marked read only with its last part. It
used to be the first twelve hundred characters of each, which is a note
and the first exchange of a conversation; what was said after that never
became a fact. A call files every fact worth keeping, however many. In a thread the person took part
in, what they say about their own life is kept even when said in passing
(what they did, where they went, what they own, who is in their life, a
number or a date they gave), and somebody else's general advice, an
assistant's included, is not, unless they said they took it: reading a
person's chats with an assistant once filed the assistant's tips and none
of the person's own news. The reading has no count of its own: it lists
what is waiting a page at a time and goes on until nothing is left, the
allowance is spent, the model stops answering or the dream's deadline ends
it. What is not read in this dream is read in the next, and the backlog is
reported as a number the person can see.

**Divide what has outgrown a page.** A page past forty facts is put to
the model once — three to eight themed groups, a slug each, at least
three facts a group — and the facts move to children under it
(`projects/lantern/service-configuration`), keeping their
identifiers and taking new numbers; both histories say so, and both
pages are due a fresh opening. The model is shown the pages already
under the one it divides, and a group that is one of them joins it
rather than making a second page beside it. The person's own page divides the same
way, into topics: who they are stays, their finances go under it. A turn reads twenty facts of a page and the tool shows
sixty, most recently wanted or changed first — by number they were the
oldest twenty, and the fact filed last week never reached a prompt. It
then says how many more there are; `get` with `from` lists them all, in
number order, sixty at a time.

**Write up the month.** One call for the month in hand, from a digest
assembled without a model at all (`digest.go`: commits by repository,
the threads the person took part in by channel and by first words, their own
notes, with the noise dropped). Other people's channels are not in it:
a month written from a count of threads the person never opened is a
month about somebody else. Then the months before, most recent first,
where the person's own record amounts to something. A
month whose page reads like a guess ("suggests", "likely", "must have")
is owed again, after the months with no page at all, because a page
that says what a count implies is not a diary.

**Rewrite what changed.** A page that gained four facts today is a page
whose opening no longer says what it is about. The same pass merges the
facts that say the same thing — the older keeps its number, the newer
goes dormant carrying a pointer to it. Never deleted: a merge the person
disagrees with can be undone. That pass asks a model, which is what lets
it merge two wordings of one statement. A line the nightly pass finds
says nothing, or finds the page already says in the same words, goes the
same way rather than away. The knowledge page lists them under the facts,
greyed, each saying which number absorbed it.

The fold at the write boundary is the same idea with nobody watching, and
it is deliberately much narrower. A new fact is folded behind an older one
only where the two are the same sentence written twice — identical once
case, spacing and the punctuation words are written with have been taken
off — so a conversation filed today and one filed a week ago end as one
statement with both days' evidence and a dormant row behind it.
Everything else stands, and both rows are recalled.

That is narrow because the search behind it is a vector floor and a name
check, and neither can see the difference between "the rent is 4200 a
month from March" and "the rent is 3100 a month from March". They share
March, they sit on top of each other in the vector space, and one of them
is this year's. A change of amount, date, frequency or who is responsible
carries no negation and reads as a rewording, so the newer row went
dormant behind the older: the page kept last year's figure, normal recall
never carried this year's, and nothing in the conversation said so. Two
candidates that disagree about any number, date or quantity word are now
not twins at all.

The one thing that does put an older fact behind a newer one is a
negation. "She prefers tea" and "she no longer prefers tea" name the same
things and sit on top of each other in the vector space, so neither the
similarity nor the name check can tell them apart — and they are the pair
it matters most not to lose one of. Where exactly one of two sentences
carries a negation both rows stay and the later statement is the one the
page states — but only where the later one is evidenced at least as well
as the earlier. A fact whose quote was nowhere in what the run was shown
is inferred at half confidence because the model may have composed it,
and letting that supersede something the person said is the agent's own
paraphrase winning an argument with its source. The inferred
contradiction stays as a row of its own instead.

**Fold the person into self.** A page under `people` that names the person
themselves — by username, by a word of their name, by its slug — is
`self` under another name, and the dream folds it in. The filing and the
memory tool route such a path to `self` before it is written; this is for
the page that was made before those rules, or by a model that spelt them
differently, and for the conversation that, asked to consolidate the two,
crowned the duplicate.

**File the orphans.** Pages under `notes` are offered a home. A move to a
path that already exists is made; anything else is a proposal with a
button, because a hierarchy invented while nobody is watching is one the
person will not recognize.

Then the dream splits in two.

**The quiet half** is arithmetic and no model runs in it. Importance is
five things: how many facts a page has, how many links, how recently it
was wanted, what kind of thing it is, and a fortnight of grace for being
new — that last one because the other four make a trap between them, in
which a page written in the last dream has never been used, so is not in the
index, so nothing can use it, so it never will be. Every link is
downscaled a little; then any link whose *both* ends were wanted today
rises. Down first and then up, so a link used today ends the dream above
where it started. Importance is recomputed, facts nothing has wanted in
half a year go dormant, and pages that fall under a threshold the graph
sets for itself — mean importance minus a standard deviation scaled by
how far past its intended size the graph has grown — leave the index.
They are marked dormant, never deleted, and a page that has not yet had
forty-five days to be wanted is exempt.

**The generative half** walks the graph from what matters, five steps,
weighted by link strength with enough jitter that it does not take the
same path every dream. It puts the two ends of the walk to the model and
asks whether there is a real relation between them. "No" is the ordinary
answer and the right one: almost everything in a person's life is
reachable from almost everything else in five steps. When the answer is
yes, a typed link is written with the sentence that justifies it, at half
the weight of one somebody stated — it earns the rest by being useful —
and marked proposed, so the agent speaks of it as a guess until somebody
makes the same link themselves.

This is the only phase that adds a relation nobody typed, which is the
whole reason to keep a graph rather than a list.

**Rehearsal** is last, after the vectors are written, because it asks
the graph by meaning and everything filed in this dream has no vector until
then. The agent writes down the questions the person is
most likely to ask tomorrow, tries each against its own memory, and
records the ones it cannot answer. Each question ends one of three ways:
*answered*, when the model names a fact it was shown that answers it;
*gap*, when the graph was asked and had nothing, which is what the person
would hear as "I don't know" tomorrow; or *unknown*, when the question
could not be tried at all — no embedding model, one that did not answer, a
database that did not, a model that did not answer, an answer with no fact
behind it. Every failure path is unknown rather than either of the others,
because a gap that was really a timeout would send the person chasing an
answer their agent already has. Only a search that ran and came back
empty is a gap: the search says so itself now, rather than the phase
asking afterwards whether an embedding model was configured — a provider
that timed out was configured, so an outage read as a graph full of holes.
The judge has to say so too: its answer must carry the field that says
whether the question was answered, or the verdict is unknown. Read as a
plain yes-or-no, an absent field was a no, so any object at all that was
not the one asked for passed for the model having looked and found
nothing. The dream row counts all three,
and the Dreams tab reads "12 rehearsed, 3 gaps, 4 unknown". Nobody reads
the answers; the failures are the point. A gap found at three in the morning costs one model call,
and the same gap found mid-conversation is the person watching their
agent say it does not know. Gaps are written down, never filled: a run
with nobody present inventing answers to its own questions is how a graph
fills with fiction.

### Recorded words and lookups in a dream

A dream that sees recorded words (a meeting recording, or a page whose
facts cite one) is held to lookups for the rest of its turn:
`internal/agent/tools/recording_evidence.go` follows each citation of what a
lookup returns, through facts and pages, to the documents underneath. A
citation whose origin cannot be established, such as a document deleted or
replaced since a fact cited it, counts as recorded: the turn is held to
lookups and still sees the result. Only a failed database read refuses the
lookup. Every citation is followed, a batch at a time, with no count that
refuses a large page.

### When the reading stops

Each night's row says why its reading stopped. When the last two finished
nights both stopped on a fault (the model went quiet, the day's allowance
ran out, or the provider refused) with documents still waiting, the feed
gets an alert, "Dreams have stopped reading", with what they read and how
much waits (`internal/agent/dream_stall.go`). The card is replaced while
the nights keep stopping and resolved by the first night that reads again.
A night the server restarted under, or one that ran out of time, does not
count.

## The big picture

Facts answer questions a fact is close to. A question about a whole, "what
are the strengths and weaknesses of the product these repositories make up",
has no fact close to it, and recall used to answer it with a handful of
scattered details. Four layers above the facts answer it, each written
bottom-up from the one below.

**Components and dependencies, read by a program.** For code the device reads
the build files of every checkout (Go modules, npm, Python packaging, Cargo,
CMake, and jhbuild module sets, which name other repositories) and sends each
checkout's dependencies, components and activity with its profile. A
component is a subdirectory with its own build file, or a module a build set
builds from this checkout; it becomes a page under the checkout's page, so a
repository holding forty libraries is forty pages. Dependencies become
stated `depends_on` links between checkouts and components, with the build
file as evidence, and a pass replaces only the links it wrote. How busy a
checkout is (commits and authors over 90 and 365 days, issues and merge
requests where a source has them) is one fact on its page, updated in place.

**Overviews, for every kind of page.** An overview is several short
sections on a page: what it is, its parts, how it relates to what it is
linked to, what has been happening, what stands out. The dream writes them
after the openings, deepest pages first so a parent reads its children's,
and only for pages with something to say (three facts, or pages under
them). A fingerprint over what an overview was written from, the opening,
the facts, the children's overviews and the linked pages, decides when one
is rewritten, so a page nothing touched costs nothing. A checkout's overview
also reads its readme, its build file and two entry points from the indexed
source. `teanode agent memory overview <path> --rewrite` asks for one again.

**Themes, found by clustering.** The dream groups pages more linked to one
another than to the rest (label propagation with a modularity penalty, then
the groups merged again until nothing changes, deterministic by page id),
over every stated link, build dependencies weighing double. Pages linked to
nearly everything sit out and join a group afterwards, so one hub cannot
merge the graph into one group. Groups become themes under `themes`, and
the themes are grouped again into a second level. A theme keeps its path as
its members change, is linked to them with `about`, gets its overview from
theirs, and goes dormant rather than away when its group dissolves.

**Reflections.** A few themes a night, those whose overview changed, are
asked for higher-level observations: a pattern that repeats, a tension, a
trend, a risk, a question nobody answered. Each must cite at least two pages
or facts the model was shown, or it is dropped. They are facts of kind
reflection on the theme's page. A new round is shown the observations
already standing there, by name, and adds to them: it may name one it
replaces, which is superseded by the new one, or retire one that no longer
holds, with what contradicts it, which is struck. One it does not name
stays, so a round that says less, or nothing, takes nothing away. At most
20 stand on a page; past that the oldest is struck, and its history says
why. Once a week the top-level themes are reflected on
together, onto `self/reflections`.

**The survey.** A broad question is answered by asking each overview in
scope for its part of the answer, several at once, each run free to look up
facts, documents and code but not to change anything, then combining the
parts into one report whose sections follow the question and whose
citations are kept. The scope is a theme, a page, or everything. The agent's
`survey` tool (offered only when the person is there) starts one in the
background unless told to wait, and the conversation is woken with the report;
`teanode agent survey` starts one with the `StartAgentSurvey` mutation and
asks for it with `GetAgentBackgroundWork` until it is done, so no request is
held open for the minutes it takes; the `SurveyAgentMemory` query still runs
one in its request. Its runs are of kind survey. A survey asks every
page in scope that has an overview, six at a time; the report ends with what
it covered, what failed, and, counted by the code, how many pages in scope it
did not ask because they have no overview yet, so an answer drawn from a
selection does not read as one about everything.

**What an overview covers.** An overview's prompt shows at most thirty of a
page's children, of a theme's members and of its links, the most important
and strongest first, and says so when there are more, so the overview does
not describe the most important as the whole. `teanode agent memory overview`
(the `AgentOverviewState` query) says how many of each there are and how
many the prompt shows, how many of those shown had no overview of their own,
and whether what the overview is written from has changed since it was
written.

**Recall.** Recall carries a chosen page's overview section and a theme's
reflections, and every prompt's index opens with the top-level themes. Each
overview section has a vector of its own, so a page is found by the section
that answers the question, and the section carried is the one that matched,
else the one sharing most of the question's words, else the first.
Sections are embedded for the 5,000 most important pages with an overview;
a page past them keeps the vectors it already has until its overview
changes or it goes dormant, and gains new ones only once it is among them
again.
`teanode agent memory recall --explain` says what each search found and
why each page and fact was carried or left out.

**Lessons from verified work.** Before the pass that files what a
conversation taught, the same stretch is read with the commands run in it,
each numbered with what it printed and its exit code, for what the work
taught: when it applies, what worked, what to avoid, how it was verified. A
long command or output is shown as its head and its tail, with how many
characters were left out between them. A stretch longer than one call holds
(about 40,000 characters) is read whole, in consecutive parts split between
messages, each in a call of its own that is told it is "part 2 of 4 of this
conversation" and that the earlier parts were read separately; a call may file
three lessons, or one for every 5,000 characters it read when that is more.
The code keeps a lesson only when a command it names, among those in the part
it was read from, ended with exit code 0, so what the assistant said about its
work is never enough, and a part in which no command succeeded is not read at
all. An answer that cannot be read loses that part's lessons alone. When a
part's call fails, the filing stops where the lessons stopped and the rest
waits for the next run; when that was the first part, the run fails and is
tried again with the mark where it was. A lesson is a
fact of kind `lesson` under `lessons/<topic>`, with the command as its
evidence; one nearly the same in meaning as a lesson already filed, or filed
from an earlier part, is not filed again. A turn is shown
the two lessons nearest its words, apart from the rest of recall; they are in
the prompt only, so a turn that repeats one without running anything cannot
file it again. The Claude Code and Codex sources keep only what was said, not
the commands, so lessons come from the agent's own conversations.

**The retrieval plan.** The same fast call that judges how deep a typed
message deserves also says how to search for it: at most two focused
searches for a message that refers to things indirectly or needs two things
found, and whether it asks about a whole area. Recall fuses the planned
searches with the message's own, follows the strongest links of the top page
they found one hop, and for a question about a whole area counts the pages
whose overview sections it matched twice and says a survey reads all of it.
No model call is added, and the overlay's budget is the same. A turn and
`agent memory recall` run the same code for the same plan, so a question
and its plan replayed through the command carry what the turn carried,
against the graph as it is now; `recall --explain` names each query of the
plan and where each page ranked in it. A survey whose
scope holds more pages than it asks takes the ten most important whatever the
question, then the pages whose own vector or overview sections are nearest
the question, then the most important of the rest.

**Which model does what.** The overviews, the reflections (the weekly one
too) and each page's run of a survey are judgments, a few calls a night,
and run on `agent.models.synthesize`, which falls back to `research` and
then to `default`. Naming a theme is a short label over a list and stays
on `scan` with the rest of the night; a survey's combining call runs on
`research`. The dream's budget covers the synthesize calls the same as the
scan's.

## Facts that say nothing

A page already carries three things: its name, what kind of thing it is,
and that it exists. A line repeating any of those is not knowledge, and
it is worse than an empty page, because "Formatting is a project or work
channel." reads like something was learned.

This happened at scale on the first real ingest. A dream working
coarsely — titles only, because the backlog was thirty thousand things —
was told it could file "what a title plainly establishes", and a title
plainly establishes only that the thing exists. Twenty-two per cent of
the graph became "X is a project or work channel" and "the X work
channel had activity in September 2026".

The prompts say not to now. The rule is also in code, because a prompt is
a request and the same request will be made of a different model next
year: take the sentence, subtract the page's own name (allowing for the
ends of words moving, so "Unstack" covers "unstacking"), subtract
the words that only say what a page is, subtract dates. If nothing is
left, nothing was said. It errs towards keeping — one surviving word of
substance is enough.

## The person's own records

A page is the agent's own writing. The person's records are not: a contact
card, a mail message, a calendar event or reminder, a message of an agent
conversation, a finance transaction or receipt, a passage of a recording.
They live in their own tables, owned and permissioned there, and the graph
does not copy them. A **record link** (`agent_record_link`) joins a page to
one of them by kind and identifier and says what the page is to it:
`is_contact`, `wrote`, `received`, `attended`, `organized`, `spoke_in`,
`mentioned_in`, `paid`, `paid_by`, `receipt_for` or `about`. Only the kinds
of record and the relations that fit them are accepted (a page cannot have
`spoke_in` a transaction). A link has the status a link between pages has,
`stated` or `proposed`; a recording passage is the recording's identifier
plus a range in milliseconds, so one recording can be linked at many
places. Every link can be walked both ways: from the page to the records,
and from a record to the pages (`ReadRecordMemoryLinks`, and for a
recording the pages whose passage overlaps a range).

Nothing about the record is stored, so reading a link means finding the
record again, and that is where access is decided (package `recordlink`).
The person's own dashboard and command line see every link of their own
agent's pages. The agent sees a record only when it could read it anyway:
a contact in an address book with `AgentGranted`, an event or reminder in
a calendar with `AgentGranted`, a message in a mailbox the agent is
granted, a transaction whose finance source is switched on (a receipt: any
finance source switched on), a conversation message of its own agent, a
recording of the person whose agent it is. Any other link reads to the
agent as one it may not open, with no title and no card. A record that is
gone, or that is another person's, reads as unavailable to both, and the
link can still be removed. A link never widens what the agent can read, and
making one does not check the grant once: every read does.

Linking never creates a contact card. `remember_apply.go` explains why pages
must not: it once created hundreds of empty cards. A link points at a card
that exists, and the person's `SetAgentNodeContact` takes only a card from
one of their own address books and writes the page's `contact_id` and a
stated `is_contact` link together. A page names its card by the card's ID
alone, with no foreign key, so deleting a contact (or the address book it is
in) takes both off every page that named it, and the account's own card with
them, unless a card of that ID is still in another of the person's books.
The page and what it remembers stay, and the dreams may tie it again.

What the agent says about a link follows the same rule as a link between
pages. It may *propose* one, and a proposal reads as a guess ("perhaps")
everywhere. It states one only on the person's own words: `link_status:
stated` needs a `quote` that is in the person's last message of the
conversation, and a run with nobody present cannot state at all. Taking
away a link the person stated needs their words as well; a proposal is the
agent's to withdraw. A proposal made again never takes a statement back.

The titles of records come from outside (a mail subject, an event name, a
merchant), so the memory tool marks a result that carries one as untrusted
and the loop fences it as data. A page recalled into a prompt names the
records it is linked to by kind and title and nothing more, inside the same
fence, and only those the agent may read; a recording's title is left out
there, since recorded words reach a prompt only as marked evidence. The
self card in the prompt is read only from an address book the person gave
the agent.

Evidence of a fact can name a record too. The kinds are the record kinds
(`contact`, `mail`, `calendar_event`, `reminder`, `conversation_message`,
`finance_transaction`, `finance_receipt`, `recording_passage`); a passage
carries its transcript run and range so a click opens the recording at
that place. Evidence that is a document read from a sent message is shown
as the mail item it was read from.

A dream makes the links nobody should have to make by hand
(`dream_record_links.go`, after the pages are divided and before the
overviews are written). It asks no model and spends none of the dream's
share. It **states** a link only where the match is certain: an address of a
person page that is on exactly one card of a granted address book and on no
other page (the page also takes that card as its contact); a speaker name the
person confirmed on a recording that is exactly one page's name or alias,
for each turn of that speaker (the identity that is the person themselves
goes to the self page); the sender of a message in a granted mailbox's Inbox
or Archive (`wrote`) and the recipients of a message in its Sent folder
(`received`), by exact address; the organizer and guests of an event in a
granted calendar, by exact address (`organized`, `attended`); and, for a
receipt already matched to a transaction, the receipt link of each page that
has `paid` or `paid_by` that transaction, with the same status. It
**proposes** a guess: a card whose full name is exactly the page's and no
other page's; a project whose name is a whole word run in the title of an
event or reminder (`about`); an organization whose name is exactly a
transaction's merchant (`paid`, the page being the one the money went to).
A dream makes every link it finds, and looks at the newest records of each
source (a hundred messages per folder, fifty recordings, two hundred
transactions) and at every event of a granted calendar. A link already there is left alone and a
statement is never turned into a proposal. Every record is checked with the
same resolver the agent reads links with before the link is written, so a
record the agent was not given is not linked. A link the person took off a
page is kept in `agent_record_link_dismissal` and not made again, until the
person makes it by hand. There is no separate button: "Dream now" runs it.

The agent reaches all of it through the memory tool: `links` (a page's
records, each read under the grant), `backlinks` (the pages linked to a
record), `link` and `unlink` with `record`. `get` of a person's page
includes the linked card when its book is granted. The same operations are
in GraphQL (`ListAgentRecordLinks`, `ReadRecordMemoryLinks`,
`LinkAgentRecord`, `UnlinkAgentRecord`, `ConfirmAgentRecord`,
`SetAgentNodeContact`, and `recordLinks` and `evidenceRecords` on
`AgentGraphPage`) and the command line (`teanode agent memory
links|backlinks|link --record|unlink --record|confirm|contact`).

A person's page holds one link per passage of a recording they spoke in, so a
page lists a recording once per relation, not once per passage: the row is the
first passage by start time, `passageCount` says how many the row stands for,
and `recordLinkCount` counts rows. The grouping is
`recordlink.GroupPassages`, shared by GraphQL and the memory tool's `links`.
`UnlinkAgentRecord` and `ConfirmAgentRecord` with no passage range act on every
passage of the row; a range narrows them to one.

## Traceable

Every write files a revision against the page: what kind of change, who
made it (the person, the agent, the job that files conversations, the
a dream, a source being read), what it moved, and what was there
before. A link files one against *both* pages it joins, each naming the
other end.

Without the "before", a history can be read but not undone, which is the
half somebody wants at the moment they go looking. Without the actor, a
page a dream wrote and a page the person wrote look identical.

A fold and a striking each have their own kind, because a page whose
history says "merged two facts" for three quite different decisions is a
history nobody can act on, and each says why beside it. The one write
that really removes a row is the person's own "forget this", and its
entry carries the whole fact — its kind, its evidence, how sure of it the
agent was, when it was true, who read it — since after that the journal
is all there is.

Every page and every fact also carries the **build that last wrote it**,
which is what lets a newer version of the program go back over what an
older one filed. A graph outlives its code: the rule above did not exist
when those twenty-eight lines were written, and nothing could find them
afterwards except a person with a regular expression. Now the first thing
a dream does is offer everything an older build wrote to the rules as
they stand, strike what fails them — in the page's history, as the
dream's doing, with the words it used to say — and stamp the rest
so tomorrow looks elsewhere. A line an older build worded badly — "1
commits by 1 people, July 2026 to July 2026" — is reworded rather than
struck, since the source it came from may be paused and never say it
again. The same pass removes pages that say nothing at all: no opening,
no facts, nothing under them, no links, two days old. A source names a
channel and makes a page for it; a page that has stood empty for two days
is not going to fill, and is made again if the name comes up. No model
runs in that pass: a rule worth applying to a graph unattended is one
that can be stated in code.

Revision numbers are taken from a high-water mark on the page, the same
way fact numbers are, so they rise and are never reused. A link written
again with nothing changed files nothing — the quiet half writes every
edge every dream, and a history full of changes nobody made is a history
nobody reads.

It is on the page in the dashboard, in `teanode agent memory history
<path>`, in the API, and in the agent's own memory tool as `history`, so
the agent can account for a line the person does not recognize instead of
guessing at where it came from.

## Sharing

A person can share a page, and everything under it, with one person in a
circle they share or with a whole circle they are in
(`docs/subsystems/circles.md`). `docs/decisions/20261016-shared-knowledge-is-read-where-it-lives.md`
says why it is read where it lives rather than copied; this is how.

**The share** is a row in `agent_page_share`: the owner's agent, the path
that is the root of the shared subtree, a person or a circle, and whether
the quotes are shared. A share of `people/a` reaches the page at
`people/a` and every page under `people/a/`, and never `people/ab`: the
boundary is a slash. The same path shared with the same person twice is one
share, and sharing again changes the quotes. The owner has to have a page
at the path, and has to share a circle with the person, or be in the
circle. A reader is reached by a share to them while the two still share a
circle, or by a share to a circle while both are in it, and only while the
owner and the reader both have `agent:use` and `circle:use` and the reader's
account is not disabled (`reachingPageSharesQuery`, with the same permission
test the Health and Location reach queries use): an operator who takes either
permission from a role has switched sharing pages off for those people. Leaving a circle, or
being taken out of one, ends in the same transaction the direct shares
between two people who no longer share any circle, and the shares the
person made to a circle they are no longer in. A share to a circle that
somebody else left needs no deleting: it stops reaching them by the join.
Taking a share back, or any of this, removes the page from the reader on
their next read, because there is nothing to remove.

A share is a path and not a reference to a page, so the code that moves and
removes pages keeps it true. `MoveAgentNode` rewrites the path of every share
at or under the moved page, so a share follows the page it was made of (and a
share under the moved subtree follows it too). A page moved into a shared
subtree is shared by that share, and one moved out of it is not: the memory
tool's `move` answer says whom the page is now shared with, or that it no
longer is. `DeleteAgentNode`, which a merge ends with, ends the shares at or
under the deleted page, and creating a page at a path ends a share left there
by a page deleted before shares ended with it, so a page made at an old shared
path is not shared.

**What a reader sees** is made in one place, `internal/agent/shared_memory.go`,
and it is the only code that reads another agent's graph. The memory tool,
the GraphQL operations, the command line, the dashboard, the TeaNode phone app and
the prompt all go through it, so what is left out is left out once:

* A fact's quote, unless the owner shared the quotes, and never the quote of a
  fact any of whose evidence is a chat (what the owner's agent filed from a
  chat with other people, or a chat archive or coding session document) or a
  recording (a recording passage, or the journal document filed from one),
  since that is the words of the others in it. Where it was read is said in the
  owner's terms and no more: "from Ada's mail", "from Ada's mail and
  conversation", "from Ada's chats", never which mail or which document. The
  quote shown is never one of evidence from the kinds below, either.
* A fact whose evidence is all from a kind that has a sharing of its own, with
  levels: a finance transaction or receipt, a recording, the location journal,
  or a calendar event marked private (`sharedEvidence.isWithheld`). A page share
  must not go around those. A fact with any other evidence, or none, or the
  person's own words (`person`), is shown. A search leaves such a fact out
  too. Health readings need no rule here: a turn that read Health is never
  filed (`withoutPrivateTurns`), so no fact rests on it. The owner is told how
  many a share keeps back in its preview (`withheldFactCount`,
  `CountWithheldFacts`): "3 facts from finance, recordings, location, private
  events, or records that are gone stay private", on the dashboard, the app, the
  command line and the memory tool's `preview`; the reader is never told.
* The page's overview. A model writes it from the page's links, its children
  and their openings and the quotes, so it can name a page that is not shared or
  repeat a quote the owner did not share. The view says "The owner's longer
  overview of this page is not shared." (`models.SharedOverviewNotice`).
* A summary that the model may have copied from something the reader is not
  shown: the page's opening is left out of the view, of a listing and of a
  search hit when the page has a fact that is itself kept back (`isWithheld`,
  above) or a fact read in a chat or a recording (`isOthersWords`), and when it
  quotes somebody and the owner did not share the quotes. Quoting somebody is a
  span between quotation marks of four words or more (`quotesSomebody`, in
  straight and curly double and single quotation marks, angle and corner
  brackets; eight characters for a language written without spaces; a single
  quotation mark opens a span only when it does not follow a letter or a
  digit, so an apostrophe does not). The rest of the sentence would be built
  around what was copied, so none of it is kept (`sharedSummaryFor`). The facts
  looked at include the dormant and the replaced ones, which are not shown: the
  summary may have been written while they were on the page. A search does not
  find such a page by a word on its summary; it decides this for the pages the
  search finds, and searches again without the ones it left out, so the cost
  follows the hits and not the size of what is shared (`isSummaryLeftOut`).
* Evidence that cannot be found counts as evidence that is kept back: a
  document no longer in the archive, a private event deleted since the fact was
  filed, and an event in a circle's calendar, which is not the owner's own. The
  fact is not shown and its summary is left out (`sharedEvidenceOf`).
* A link, unless the page at its other end is shared with the reader too, so
  a link never names a page the reader was not given. The owner's other pages
  are not named anywhere. And never the note on a link: the owner's agent wrote
  it from pages and sources that are not shared, and it is not filtered, it is
  not there.
* The dream's reflections and lessons. They cite the owner's other pages and
  say what nobody said.
* Anything of an owner whose account is disabled: the shares stay for the
  owner to take back, but `ListPageSharesReaching` joins the owner's account, so
  they reach nobody while it is off.
* Everything about a page that is not what it says: its importance, its
  contact card, its history, the identifiers of its rows.

The name, the opening and the facts are shown as they are written (the opening
with the exception above), with the fact numbers the owner sees, so the same fact is
`people/a-grandparent#3` to both of them. A page that is not shared, a page
beside one that is, and a page the owner does not have are all answered the
same way: not found.

**Reading it.** In the memory tool, `get`, `index` and `search` take `owner`,
the sharer's username. `search` without it also searches what is shared, after
the person's own results, each hit marked with its owner; the search is by
words, because the vectors are the owner's, and it matches only what the
reader is shown of a page: its path, name and aliases, its summary when that is
shown, and its facts. A word that is only on a summary that is left out finds
nothing. A write that names an owner other
than the person is refused before it is looked at, and so is every other
action that is not a read of shared pages. `shared` lists everything shared
with the person, `share`, `shares` and `unshare` are the person's own, and
`share` is a granting call, so the person is asked first, by a card that says the page
goes with everything under it, who it is for (a circle with how many people it
is) and whether the quotes each fact was read from go too. `preview` shows what
a share would show, which pages it reaches (the first fifty paths and the total,
and that a page added under it later is shared too) and how many facts it keeps
back (`PreviewAgentPageShare`), and shares nothing, so the person can decide
first. The prompt
carries a "Shared with you" section as a block after the history
(`<shared_with_you>`, `sharedIndexOverlay`), read afresh for every turn and not
kept in the half-hour snapshot of the front of the prompt, so a share taken back
or a circle left is gone from the next turn and the cache of the front is not
touched: the shared roots with their openings and whose they are, at most
twenty, then "N more; memory index owner:<username> lists them", so nothing is
cut without saying so. It is left out of a run
nobody is at, of a chat of several people (whose members were not each given
the same pages), and of the dream, which never reads shared pages.

A fact of a shared page is cited with its owner, `people/a-grandparent#3
(shared by Ada)`, and linked as `[name](memory:people/a-grandparent#3@ada)`,
which opens `/knowledge/people/a-grandparent?owner=ada` on the dashboard and
the same page in the app. On the Knowledge page the shared pages are listed
under "Shared with you" in the sidebar, grouped by owner, and each opens read
only with its owner shown; the person's own pages show who each is shared
with, and a Share action that shows exactly what the other side will see
before anything is shared. The "Shared with you" section has a search box, and
the app's Knowledge search lists a "Shared with you" section of hits: both ask
`SearchSharedAgentPages`, the search the memory tool makes of shared pages, and
each hit says whose it is, and the answer says when more matched than it gives
back (`hasMoreHits`), taking the owners' hits in turn so that one owner with many
matches does not fill it. `teanode agent memory share|shares|unshare|shared`
(`shared --query words` searches) and `memory get --owner` are the same on the command line
(`docs/reference/command-line.md`).

**Never copied.** The result of a shared read starts with a marker line
(`tools.SharedPageMarker`), and the conversation stores it. The run that
files what a conversation taught (`remember_shared.go`) refuses a fact whose
quote, or its own words where it has no quote, occurs in text from a shared
page (a marked tool result, or the sentence of an answer that ends in a
citation of a shared fact) and does not occur in anything the person said.
The refusal happens before the fact takes up the run's allowance or opens a
page, is logged with "this came from a page another person shared; cite it
instead of writing it down", and is counted on the run's title as "N not
written down because they came from a page another person shared", the way
a quote that was not found is counted. What the person said in the same
conversation is filed as always. The dream's reading goes through the same
filing and is shown no shared text, because the dream cannot read a shared
page at all.

Both checks read the conversation as stored, where the marked tool results stay
whole however far it was compacted. The note that stands in for a compacted
part is a model's reading of it, so it can hold words from a shared page
without the marker; a note written from a part in which a shared page was read
ends with the marker and a sentence saying the words are theirs (`sharedPagesNotice`;
`sharedRecordingsNotice` and `tools.SharedRecordingMarker` for a shared
recording), and an earlier note that carries it passes it on when notes are
folded. The check on words still compares against the stored results and not
the note, so a paraphrase in the note is a thing the model is told about and not
a thing code refuses.

A shared recording is stricter, because a paraphrase of it passes a check on
words. In a turn in which a tool answered with `tools.SharedRecordingMarker`,
the filing run is shown only what the person wrote, and the lessons run reads
none of the turn (`withoutSharedRecordingTurnsIn`). A fact from the agent's
paraphrase of the recording therefore has nothing to rest on. Only the turn
that read it is held back: a later turn that answers from what the
conversation already holds is filed like any other. A shared page is
still held to the check on words alone.

What the reader's agent learns about the same subject is learned in its own
graph, under its own page, and the two pages can disagree. They are two
people's knowledge.

## Vectors

Pages, facts and passages carry their vector and the name of the model
that made it, in columns on their own rows. Where the pgvector extension
is present an HNSW index is built over each — as an expression index on
the `real[]` column, so the same rows still serve the Go path — and
where it is not, cosine is computed in Go over a bounded candidate set.
Both go through one interface (`database_vector.go`); nothing above it
knows which ran.

Passages are embedded at 512 dimensions rather than 1536. A corpus of
this size at full width is most of the disk for a difference nothing can
measure at this scale.

| | value |
| --- | --- |
| passage vector width | 512 |
| candidates ranked without the extension | 1000 |
| similarity that means "the same page" | 0.94 |
| decay floor | 0.15 |
| status half-life | 90 days |
| event half-life | 1 year |
| how-to half-life | 3 years |
| how long a dream may run | 45 minutes |
| pages the index is sized for | 400 |
| passages embedded per ingest run | 2000 |

## Recall, once a turn

Words and meaning, both, merged by reciprocal rank fusion — a full-text
search over pages, facts and passages, a vector search over the same, and
one ranked list out. Age breaks ties: it takes at most a twentieth off a
fused score, so an old exact match gives up a few places to recent ones
almost as good and no more, where multiplying by the whole decay sank a
years-old answer under every match from this month. That a fact was
inferred rather than said still costs it in full. There is no minimum word length any more; the
previous version needed a word of four letters before it would search by
meaning at all, so "who is he?" recalled nothing.

The question is embedded once for the turn and the vector is kept by the
words it came from, so the graph and the documents rank against the same
call and a tool that searches for the same thing later in the turn pays
nothing. Nothing is backfilled here either: giving twenty vectorless rows
their vectors, for rows this turn was not going to read, stood between
the person pressing return and the model being asked anything. The
night's embedding stage does it, two hundred at a time, with nobody
waiting.

An expanded page shows the facts the question hit, not the facts that
happen to be oldest. The store hands a page's facts over by number, which
was the whole page while a page held a handful; on a page of fifty to
ninety it meant the five oldest sentences whatever had been asked, and
the matched sentence was left to the loose-fact loop, which by then had
neither a block nor a token to spare. So sixty are read, and a page shows
the facts the search matched, up to five, in the order it ranked them,
and its first fact as well where only one was matched; filling up to five
with a page's oldest lines spent the room on opening remarks. A page the
fact search matched nothing on, found by its name or its meaning, shows
its opening and first two facts, and at most two such pages are carried:
months with an opening and no facts of their own used to take every page
slot. The facts the search matched on pages that were not expanded go in
together, as one block, so up to ten of them fit where three used to.
What is shown is laid out by number all the same, so the block still
reads as a page and its `#n` references climb.
A fact keeps its vector when it is struck, folded away or superseded, so
that what a page used to say can still be found; recall is the side that
leaves those out, since a sentence the page has taken back is not one to
put back in its mouth.

What counts as used is what was carried. A page's block is built,
measured against the budget, and only then written and its facts marked —
the other way round, a page that turned out not to fit still moved
`used_at` on every fact in it, and `used_at` is what feeds importance,
decay and tomorrow's index. A page over the budget is passed over and the
next one down is still tried, since a shorter page may fit where a long
one did not; the scan stops only when what is left of the budget could
not hold a page at all.

Nothing the search found is left out without a word. After the blocks the
overlay carries one more line saying how many more pages and facts matched
the message and are not shown, and that the memory tool's `search` with the
same words lists them and its `get` with a page's path reads the page
(`recallLeftOutNote`).

Being in the index is not being expanded. The index line says what a page
is about, which is not what the page knows, so a page the prompt already
names still gives up its facts when the turn's words hit it — only its
opening is left out, since the index line carries the first sentence of
it already.

### The same search, from anywhere

Searching and reading what the sources indexed is
`internal/agent/indexed`, and every surface calls it: the agent's
`knowledge` tool, the API's `SearchAgentDocuments` and
`ReadAgentDocument`, and `teanode agent knowledge search` and `read`
through those. It is one package rather than three copies because the
tool cannot import the agent and the API cannot import the tool, and
because a second implementation of a ranked search drifts from the first
without anybody noticing which one is wrong.

The request context cancels a search when its HTTP client disconnects.
The full-text search has a 60-second limit shared by its index probes and
ranking, or the database's shorter limit. It ranks exact all-word matches
first, then passages selected by less strict word groups. When a broad
match exceeds the candidate limit, the answer says it searched part of
the matches. A timed-out search asks the person to use fewer words or
narrow the source. The limit does not apply to writes in that transaction.

The half that knows what a question *means* is the agent's, since it
takes an embedding call: in a turn it is the run, which embeds the
question once and keeps it; from the API it is `Agent.KnowledgeMeaning`,
which embeds per search. Where a deployment has no embedding model both
fall back to the words, and the answer says so rather than letting a
reader assume the meaning was searched.

## In the person's coding sessions

For Antigravity's two memory hooks and Grok's MCP access, see
[coding sessions](coding-sessions.md#memory-into-sessions).

A Claude Code or Codex session sees this memory only if something puts it
in front of it; a tool the model has to decide to call is rarely called. The
hooks `teanode hook install` adds to those tools (`internal/cmd/hook.go`)
put it there at three moments, and `internal/agent/coding.go` decides what.

**Which checkout.** The only link from a directory to a page is the line a
checkout's profile files, "The checkout is at <directory> on <computer>.",
and the dream moves sentences off a page, so that line is often on a page
under the project's. `checkoutOfDirectory` reads every such line on the
computer the session runs on and keeps the deepest directory holding the
session's. A path on another computer proves nothing (the same path may hold
another repository, or this one at another commit), so a checkout this
computer never profiled is found by its repository instead: the hook sends
the remotes git reports, matched to the "Lives at" line the profile wrote,
and the session is told where and at which commit memory read the project.
On its own computer at another commit than the one profiled, it is told
memory may be out of date. From the line it walks up from wherever the line now is to the page named for the
checkout's folder, else the highest project above it. A checkout filed on
more than one project page (the profile's own, and an older page the dream
grew around it) keeps all of them. Lessons wait for a prompt: matched against
a whole project they were about anything at all.

**When a session starts** it is shown each project page's summary and its
liveliest facts (six from the first, three from any other the checkout is
filed on), leaving out what the profile computed (remotes, languages, where
it is), since the session can read those from the files; and the last
session held in that
directory, or anywhere in the checkout: its title, when it was last active,
the person's last three requests and the start of its last answer, read
from the chat units its source filed. The session being resumed is skipped
by its id, which is in each unit's external id. No model writes any of it:
it is what was said, and it is there as soon as the transcript is read.

**When a prompt is typed** it gets the same recall a turn does, with one
difference made while recall chooses rather than after: only the project's
page, the pages under it, the projects, things and folders linked to it by
a link somebody stated, and the topics the project links to (never a
person, a month or `self`, a broad topic that links to the project, or a
dream's guess) may be carried, with any lesson close to the prompt beside
them, so a prompt about a build does not carry mail or finance into
a coding tool's context, and pages out of scope do not spend the budget. A
fact, a lesson or a page's summary the session was shown since it started or was last
compacted is left out (the hook keeps what was shown in the user's cache
directory). A prompt under three words, a slash command or something that
arrives by itself (a finished task, a line TeaNode typed) recalls nothing, and
nothing is marked as used.

**When an answer ends** the computer's `claude-code` or `codex` source is
asked to read again now (`CaptureCodingSession`), setting its next run
time and the time of the request (`run_requested_at`) but not its
generation, so a pass already under way is not abandoned as if the source
had been edited. A pass that finishes after such a request keeps it rather than
writing its scheduled time over it (`markSource`): it may have read the
transcript before the answer was written. A computer is read by one source
at a time, the longest waiter first, and a source asked to read now goes
before the others, the earliest request first, on every page of its pass
(`claimComputer`), though never ahead of the source reading at that
moment: behind other sources part way through long passes, a capture
otherwise waited the better part of an hour. A source's scheduled pass
waits its turn like any other.

What a session is shown is wrapped in `<teanode-memory>`, so it can be told
apart from what the person said. The same blocks are on the memory tool's
`checkout` action, `ReadAgentCodingContext` and `RecallAgentCodingMemory`,
`teanode agent memory checkout`, the Recall dialog's checkout field, and
the iPhone's Coding menu. The memory tool's `capture` action
(`CaptureAgentCodingSession`, `teanode agent memory capture`) has a
computer's new coding sessions read now.

## Bootstrapping

A first ingest brings years of record at once, and a dream that reads two
thousand documents and rests six hours is a dream for a graph that grows
a day at a time. Bootstrapping is the person saying "read it all, as fast
as you can": `teanode agent dream bootstrap on`, or the switch on the
agent page. While it is on, a dream runs again at the very next tick,
waits five minutes after the person's last word rather than thirty, reads
for seventy percent of its time and up to five thousand documents, writes
up twelve owed months and divides ten crowded pages. It switches itself
off when nothing waits to be read.

It is meant for a model of the person's own. Point `models.scan` at it
(an OpenAI-compatible server such as llama.cpp or vLLM, declared as a
provider at zero price); the reading, one call at a time
(`dreamScanConcurrency`), then costs nothing but the machine's time, and a
dream that would have been a dollar of a metered service is free. On a metered
service bootstrapping is still bounded by the dream's share of the daily
budget.

One dream at a time. The job is queued under the day's date, and a dream
that crosses midnight would otherwise be joined by the new day's at the
next tick: two dreams took every worker slot between them, the ingest
starved, and the second marked the first cut short while it went on
reading. So a dream is not due while a dream job is queued or running for
the agent, bootstrap or not.

## Caveats

- **A dream is paced, not complete.** A large backlog takes several
  dreams, and the log says how many. Nothing is dropped, but a fact from
  a document read in one dream may not be on its page until the next.
- **Rehearsal asks by meaning and not by words.** The word search joins a
  question's words with OR, which is right for recall and wrong for "do
  I know this": it answers yes to almost anything, and a rehearsal that
  never finds a gap is a phase that costs a call and reports nothing.
  And only a fact counts as an answer: a page matching at a quarter's
  similarity says the subject exists, not that the question is answered,
  and counting it made every question answerable. The questions and
  their verdicts are kept in the dream's notes. Where the search cannot
  be made at all — no embedding model, or one that did not answer —
  there are no gaps rather than all of them.
- **The generative half can be wrong.** So a link it writes is stored as
  proposed rather than stated, at half weight, carrying the walk that
  suggested it as its evidence — which is what a person needs to disagree
  with it. A weight is not doubt: nothing downstream reads one, and until
  the status existed the agent repeated a guess it had made at three in
  the morning in the same voice it used for something it had been told.
- **"Which passages still need a vector" is a filter on one table**, not
  a join against the vectors. The model that embedded a passage is
  written on the passage, and the query has no ORDER BY — asking for
  oldest-first meant sorting half a million rows to return a hundred.
- **A scan page is bounded by bytes and by count.** Both, because 256
  commit subjects are nothing and 256 source files are tens of megabytes.
- **Pages are retired, never deleted, by a dream** — but a person
  deleting a page deletes everything under it.
- **Dormant is not gone.** A dormant page or fact is out of the index and
  still findable by search, which is why retiring is safe and why a
  search can return something the prompt did not carry.
