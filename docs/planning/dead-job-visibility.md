# Who hears when a background job gives up?

**Nobody is notified by the queue.** The worker logs an error. People with
`agent:audit` can look up up to 200 dead jobs, newest by creation time, in the
[admin dashboard](../../web/src/pages/agentAdmin.tsx) or with
`teanode agent admin dead-letters`. The [API](../../internal/api/v1api/apigraph/agent.go)
checks that permission. The server stores the `runFailed` preference but the
worker does not consult it. A run transcript may contain an error from an
attempt. It cannot tell the person that the queue has stopped trying.

[The retry policy](../../internal/agent/job_policy.go) gives up on the sixth
counted failure. A deferral, shutdown or ordinary job deadline does not count.
[The worker](../../internal/agent/agent.go) logs before
[FinishAgentJob](../../internal/db/database_agent.go) checks the running claim.
Only a successful update records `AgentJobDead`. The one special case at
completion clears a photo request when the worker has resolved its owner.

## What the person sees

These are the jobs whose loss can leave something visibly missing. A handler
can record a failure itself and return success to the queue. The distinction
matters when the handler exits before it can write that record.

| Job kind | What appears today | Recommended response |
| --- | --- | --- |
| `answer_later` | [A deferred answer](../../internal/agent/answer_later.go) promises to come back. A turn error can leave a transcript note. If the turn never starts, the promise can be the last word. | Close the promise in that conversation if the question still needs an answer. |
| `reply`, `send` | [Drafting](../../internal/agent/reply.go) can fail before creating a reply. [Sending](../../internal/agent/send.go) marks a final acceptance error as failed in the reply list, but an earlier error can leave a held reply. | Tell the mailbox owner once if a promised send is unresolved. Link to the reply and Sent. Never resend automatically. |
| `journal` | [A refused narrative](../../internal/agent/journal_write.go) can show a reason. A [job error](../../internal/agent/journal_job.go) can leave a touch-up or narrative [pending](../../internal/api/v1api/apigraph/journal_describe.go), hiding the next action. One job covers several requests. | End only the affected requests, keep the original writing and offer retry beside each. |
| `describe_photo`, `transcribe_photo_document` | The [viewer](../../web/src/pages/photos/viewer.tsx) can stop waiting without a new caption or explanation. A [document](../../internal/agent/photo_document_job.go) can lack searchable text even when the caption succeeded. | Show a reason and retry on the photo. Group failures from automatic library reads. |
| `recording`, `recording_brief` | [Transcription](../../internal/recordingjobs/recording.go) records some failures and uncertain submissions. A dead job alone does not finish the run. A transcript can lack a [summary](../../internal/recordingjobs/recording_summary.go) even after the one-time sweep has marked it offered. | Show the missing step on the recording. Keep the [paid retry checks](../../internal/db/database_recording_retry.go) for uncertain submissions. |
| `summarize`, `shopping_picture` | A person can request a [thread summary](../../internal/api/v1api/apigraph/mailbox.go) or [picture](../../internal/api/v1api/apigraph/shopping.go). Acceptance means queued. The old summary or picture, or nothing, can remain. | Offer retry where the person asked. Keep automatic attempts quiet. |
| `speak_first`, `evaluate`, `dream` | A [requested check-in](../../internal/agent/speak_first.go) may never appear. An [evaluation](../../internal/agent/evaluation_run.go) can lack a finish time. A [dream](../../internal/memoryjobs/dream.go) can record its own stop reason, but the live job query only includes queued and running work. | Show the last outcome on the initiating screen for explicit requests. |
| `goal`, `background` | [Goal activity](../../internal/agent/goal.go) records ordinary turn failures. [Background work](../../internal/agent/background_work.go) records failure and wakes its conversation, with a sweep for lost work. Those paths are separate from job death. | Reconcile outstanding work first. Avoid a second notice when the existing path already reported it. |
| `statement_import`, `statement_photo`, `read_receipt`, `tax_document`, `tax_mail` | [Finance imports](../../internal/api/v1api/apigraph/agent_finance_imports.go) read the job error directly. The [imports list](../../web/src/pages/finance/financeImports.tsx) shows failed and the reason. | Keep this visible result. Use it as the example for other requests. |
| `ingest`, `recording_sync` | [Source reads](../../internal/ingest/ingest.go) normally save a cursor and error. Failure before that write can leave old results. [Recording sync](../../internal/recordingjobs/recording_knowledge.go) offers stale recordings again. | Show persistent staleness at the source after checking for a newer pass. |
| `triage`, `backfill`, `research`, `extract` | Mail remains, but sorting, research notes or suggested events and contacts can be absent. [Triage](../../internal/agent/triage.go) also queues downstream work. [Catch-up](../../internal/db/database_insight.go) excludes dead triage attempts. | Group repeated failures by mailbox. Prioritize missing automatic replies over individual suggestions. |
| `alert`, `watch`, `follow_up_sweep` | A [watch](../../internal/agent/watched_item.go) or [follow-up](../../internal/agent/follow_up_sweep.go) can miss a check. [Alert decisions](../../internal/agent/alert.go) can discard stale candidates later. Silence looks like no news. | Show a coverage gap for repeated missed checks. Do not replay stale alerts. |
| `categorize`, `match_shopping`, `recording_terms` | [Transactions](../../internal/financejobs/categorize.go) can lack categories, [receipts](../../internal/agent/shopping.go) can lack matches and [transcripts](../../internal/recordingjobs/recording_terms.go) can retain first spellings. Most correction errors are logged and the summary is still queued. | Keep these on the item or in an aggregate. No separate interruption. |

## Where to start

1. Close outstanding promises and clear stuck requests first. Start with
   deferred answers, held mail, journal writing, photos and recordings.
2. Record the outcome only for a claim that finished, in the same transaction.
   Check ownership, a newer request and whether the result already exists.
   A late failure must not overwrite a success or clear somebody else's work.
3. Show a short safe reason and the next action on the item. Keep raw provider
   errors in diagnostics. For an explicit request with no screen to return to,
   honor the person's notification preference and link back once. Track
   explicit requests separately where the same kind also runs automatically.

This is a code review of current behavior. It proposes no automatic retries
of [outward actions](../../internal/models/agent.go) and changes no runtime behavior.
