# A photo of a whiteboard, notes or a document is kept as a document the assistant can find

This ExecPlan is a living document. The sections Progress, Surprises &
Discoveries, Decision Log and Outcomes & Retrospective are kept up to date as
the work goes on. It builds on docs/planning/photo-documents-execplan.md, which
made new photos be described as they arrive.

## Purpose / Big Picture

A person photographs the whiteboard after a meeting, or their child's vaccine
record, and later wants it back: "what did we write on the whiteboard on
Tuesday?", "find my son's vaccine record". Today the photo is described and the
words in it are read, but nothing keeps it as a document: the description
only says "none" for any picture that is not a receipt, a statement or a tax
form.

After this change a photo that is mostly a whiteboard, handwritten notes or a
paper document (a form, a letter, a certificate, a record) is transcribed in
full, given a title, and kept as a document of the person's knowledge, which
dreams file into their memory graph under the people and subjects it is
about. The assistant finds it when asked and points at the photo. A quiet feed
card says what was kept. Photos gains a Documents view on the dashboard, the
iPhone and Android, and each photo's details show the transcription. A photo
of a payment card is recognised and never kept, and its number is never
stored. A one-time pass reclassifies the photos already described.

To see it: back up a photo of a printed form. Within minutes `teanode photo
read <id>` shows "document: document", its title and its transcription, the
feed has a card "Kept: <title>", the Documents view of Photos lists it, and
asking the assistant for it by what it is finds it.

## Progress

- [x] (2026-12-02) Plan written; the person's decisions recorded below.
- [x] (2026-12-02) Migration 0291, models, db.
- [x] (2026-12-02) Description: the new kinds in the prompt; payment card masking.
- [x] (2026-12-02) Transcription job, the photo knowledge source, the feed card.
- [x] (2026-12-02) One-time pass over the library.
- [x] (2026-12-02) Trash, restore, place change, sharing without place.
- [x] (2026-12-02) GraphQL, command line, the photo tool (server docs too).
- [ ] Dashboard: Documents view, details.
- [ ] iPhone: Documents section, details.
- [ ] Android: Documents section, details.
- [ ] Docs, review, deploy, TestFlight, Android build.

## Surprises & Discoveries

- The job kind `transcribe_photo_document` is 25 characters and the columns
  that hold a job's kind were `varchar(16)`: `agent_job.kind`,
  `agent_usage.kind`, `agent_conversation.job_kind` and
  `agent_conversation.surface` (a run's surface is its kind). Migration 0291
  widens them to 40, and `TestEveryAgentJobKindFitsItsColumn` now allows 40.
  The reverse narrows the job and the run columns again (deleting waiting
  transcription jobs) and leaves `agent_usage.kind` wide, since narrowing it
  would have to drop or merge hourly counter rows.
- A restored photo is filed at its own date, not the date the transcription
  named, because the document's date is not kept on the photo (the contract has
  no column for it).
- The one-time pass keeps where it has got to in memory only; the claim column
  is the pass's start time, and only photos described before it are candidates,
  so a restart picks up what is left and never reads a photo twice.
- The transcription job is queued in the same transaction that stores the
  description, so a photo described as a document is never left without its
  job; the job reads the photo again and does nothing if it was described as
  something else meanwhile.
- The shared-without-place blanking also clears `documentKeptAt`.

## Decision Log

- Decision: three new kinds that are kept, `whiteboard`, `notes` (handwriting
  on paper or a notebook) and `document` (any printed or filled-in paper: a
  form, a letter, a certificate, a medical or school record, an ID), and one
  that is recognised to be left alone, `paymentCard`. A kind is chosen only
  when the board or the page is what the picture is of and fills most of it; a
  sign, a poster, a menu, a label, a screen, or a page lying in the background
  of another picture is `none`.
  Rationale: the person: "the photo should be mostly the document in
  question, so avoid picking up background signage". Date: 2026-12-02.
- Decision: payment cards are never kept as text: the description says it is
  a payment card and the words read in it are left empty, so the number is
  stored nowhere. Every other document is kept, IDs included.
  Rationale: the person chose to exclude only payment cards. Date: 2026-12-02.
- Decision: new photos as they arrive (the thirty-day rule of photo reading),
  and once over the whole library: a photo already described is a candidate
  when its kind is none and its words read are 80 characters or more, or its
  description names a whiteboard, handwriting, notes, a form, a letter, a
  certificate, a record or a document; a candidate is described again from
  its picture, which classifies it, and a document is then transcribed.
  Rationale: the person chose the whole library; reading only candidates
  again keeps the cost to the likely documents. Date: 2026-12-02.
- Decision: one quiet feed card for each document kept (no notification),
  stacked with the day's other kept documents; and a Documents view in Photos
  on the dashboard, the iPhone and Android.
  Rationale: the person's choices. Date: 2026-12-02.
- Decision: the transcription is a second model call, after the description
  says a document, from the same large preview (2048 pixels); it answers a
  title, the full transcription as Markdown (a whiteboard's diagrams said in
  words, a form's fields as "Label: value" lines), and the date the document
  is of when it says one. It is kept on the photo (shown by every client) and
  as the text of one document of the agent's "photos" knowledge source
  (ExternalID `photo:<photoId>`, URL `/photos/<photoId>`, private, no blob:
  the photo is the original), which dreams digest like any document.
  Rationale: the description's visible text is capped and unstructured; a
  document needs all of it, laid out.
- Decision: this does not go through the finance hand-on
  (`photoDocumentUnavailableMessage`, the agent attachment): it needs no
  finance, and the attachment's one-per-photo index is the finance jobs'.

## Interfaces (the contract every part builds against)

Photo fields (the `models.Photo` JSON tags are the GraphQL fields):
- `photoDocumentKind`: adds `"whiteboard"`, `"notes"`, `"document"`,
  `"paymentCard"` to `""`, `"none"`, `"receipt"`, `"statement"`,
  `"taxDocument"`.
- `documentTitle: String!` (empty when not kept), `documentText: String!`
  (Markdown, empty when not kept), `documentKeptAt: Time` (null when not
  kept).
- Blanked, like the description, for a photo shared without its place.

`ListPhotos` and `CountPhotos` take `isDocument: Boolean`: true lists the
photos whose kind is whiteboard, notes or document and that have been kept
(`document_kept_at` set), newest first as usual.

Job kind `transcribe_photo_document` (to add to every client's list of job
kinds: web/src/agentRuns.ts, ios AgentUpkeep.swift and AgentUpkeepViews.swift,
android AgentConnections.kt and ManageWords.kt, apigraph
agent_finance_imports.go if it lists kinds).

Knowledge source kind `photo` (`models.SourcePhoto`), one per agent, made by
linking (like `location`), named "photos", RootPath empty (the digest files by
subject).

Feed card: `FeedItemUpdate`, source agent, urgency whenever, picture symbol
`doc.text.viewfinder`, title "Kept: <documentTitle>", body the first lines of
the transcription as plain text (at most 300 characters), `FeedMedia{PhotoID}`,
coalesce key `photo-document:<photoId>`, stack key `photo-documents`, stack
title "Kept documents".

Command line: `teanode photo list --documents`; `teanode photo read` prints
the document's title and transcription.

## Plan of Work

Server:
1. Migration 0291 (0288 to 0290 are taken by open branches):
   `photo.document_title text NOT NULL DEFAULT ''`, `photo.document_text text
   NOT NULL DEFAULT ''`, `photo.document_kept_at timestamptz`; the CHECK on
   `photo_document_kind` dropped and added again with the four new kinds;
   `"user".photo_documents_backfilled_at timestamptz` (the one-time pass's
   claim, as `follow_up_backfilled_at`); a partial index for the Documents
   list (`user_id, taken_at desc` where `document_kept_at IS NOT NULL`). A
   reverse file and a reverse test.
2. `models.PhotoDocumentKind`: the four kinds, `IsValid`, and
   `IsKeptAsDocument()` (whiteboard, notes, document). `models.Photo`: the
   three fields.
3. `describe_photo.txt`: the four kinds with the "mostly the document" rule;
   for a payment card, the description says so without its number and
   visibleText is empty. `runDescribePhoto`: for `paymentCard` the visible
   text is emptied before it is stored, whatever the model said; a kept kind
   queues `transcribe_photo_document` (not for a video).
4. New `internal/agent/photo_document_job.go`: `runTranscribePhotoDocument`
   reads the large preview, `thinkAbout` with a new prompt
   `transcribe_photo_document.txt` (JSON `{"documentTitle","documentText",
   "documentDate"}`, the prompt-injection guard of describe_photo.txt), masks
   taxpayer numbers like the description, stores the three fields on the photo
   (`tx.SetPhotoDocument`), puts the knowledge document (`EnsurePhotoSource`,
   `PutPhotoDocument` modelled on `EnsureLocationSource` and
   `PutLocationDayDocument` in internal/db/database_location_knowledge.go:
   ExternalID `photo:<id>`, Kind `DocumentFile`, URL `/photos/<id>`, Private,
   HappenedAt the document's date else the photo's, Metadata photoId,
   documentKind, title; chunks via `ReplaceAgentChunks`), and posts the feed
   card. A photo kept already is not posted twice (coalesce key).
5. One-time pass `internal/agent/photo_document_backfill.go`, modelled on
   follow_up_backfill.go, wired beside `queueFollowUpBackfills` in
   `agent.go`: claims a person with `photo_documents_backfilled_at`, then
   queues `QueuePhotoDescription` for each candidate (decision above) in
   batches that respect `photoReadingWaitingMost`, only while photo reading
   is on for them.
6. Trash removes the knowledge document (strike the facts that cite it as
   `reconcileRecordingDocuments` does), restore puts it back from the photo's
   fields, permanent deletion removes it; a place change (`SetPhotoLocation`)
   clears the kind, title, text and kept time with the description, and
   deletes the document; `withFilesAndPreviews` blanks title and text for a
   photo shared without its place; the photo's search document includes the
   title and text.
7. Wherever per-kind lists name `SourceLocation` (shared_memory.go
   `isWithheldKind`, journal/read_sources.go, apigraph agent_graph.go's
   made-by-linking refusals, models `IsMadeByLinking`, `Describe`), add
   `SourcePhoto` the same way.
8. GraphQL `isDocument`; the photo tool's read shows title and transcription;
   CLI `--documents` and the read output; docs/subsystems/photos.md and
   docs/reference/command-line.md.

Clients (each: strings in all three languages, the demo data, screenshots):
- Dashboard: a Documents section in Photos (`?view=documents`,
  `albumControls.tsx` SECTIONS, `web/src/photos/api.ts` `PhotoListKind`
  mapped to `isDocument`), the viewer's kind labels for the new kinds and a
  "Document" block with the title and the transcription rendered as Markdown.
- iPhone: `PhotoSection.documents` and its `PhotoCollection`; the viewer's
  `documentKindRow` labels and a transcription section; demo photos with a
  kept whiteboard and a document; screenshot lines in ios.yml.
- Android: `PhotoSectionChoice.Documents` and its `PhotoCollection`; the
  viewer's `kindText` and the transcription; demo data; a screenshot test.

## Validation and Acceptance

- Go tests with a fake model: a whiteboard photo is described as whiteboard,
  transcribed, kept on the photo and as a knowledge document, and carded once;
  a payment card's visible text is empty; a background sign stays none (the
  prompt says so; the fake model answers none); trash and restore remove and
  put back the document; the one-time pass queues only candidates and only
  once.
- `teanode photo list --documents` lists it; the knowledge tool finds it by its
  words.
- Screenshots of the Documents view and a kept document's details on all
  three clients.

## Idempotence and Recovery

The transcription job runs once per description: a photo described again
(place change, the one-time pass) is transcribed again and replaces its
document (same ExternalID). The one-time pass claims each person once. The
migration's reverse drops the columns and restores the old CHECK, after
setting the new kinds back to none.
