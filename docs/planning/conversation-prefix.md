# Reuse a conversation across turns

## Finding

Compare the last request of a turn with the first of the next on the
same model. In a pair of invented turns the first user message gained
"(You reacted 👀)" when loaded from storage. It was input 0 on the API
and input 1 in the plan encoder, counting from zero. The tools and cache
key matched. Tool results were stored as sent. Neither request included
reasoning items. Time and recall were already at the end.

## Change

Build the person's message from the stored row even on the first request.
Keep the files by name there. Send their contents, reference details,
pictures and temporary notices after the latest tool results. Keep the
long instructions first on both Responses endpoints. Rebuild the last
developer message each round so that current context stays current.

Read the person's reactions on visible messages against changes recorded
in earlier replies' usage. Say what changed, including removals, with a
short fenced excerpt. Store only the message IDs and emoji, with an empty
emoji for removal. A reaction changed several times between reads has one
net change. Deliberate agent reactions already have a tool result.

Existing rows need no migration. The first request after the change can
miss the cache from the first changed item, including the prompt itself.
It reports current personal reactions once. A successful reply records
them so the next worker can reuse the prefix. Compaction, a different
tool catalog or permission changes can still replace it. A shared chat
continues to read its current authorized rows, including edits and
deletions. Never reproduce withdrawn text for a cache hit.

## Check

Compare encoded items through the last tool result on both endpoints.
Exercise a handover, ten tool calls, a reaction and a reload. Check an
actual worker restart with a disposable database. Keep private evidence
out of the stored prefix.

After ten time lookups the next request read 26,143 cached tokens and
364 fresh with the prompt first, against 4,208 fresh when the API kept
the long instructions in its own field. Only the final developer message
differed before the new answer and question.

## Model choice

A typed turn starts on the quick model even after a handover. We tried
remembering a successful handover in the final reply's usage and going
straight to the same larger model for five minutes. Record the gap in
milliseconds with cache reads if the experiment resumes. Check expiry,
model changes, compaction and restart.

In ten interleaved pairs per side, both with the prefix fix, the larger
model answered four of five simple follow-ups sooner but one took two
calls. The mean rose from 768 to 850 ms. Leave routing unchanged until
there are measurements on the plan. Only the API was timed.
