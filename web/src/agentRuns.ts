import type { Key } from './i18n/i18n'

// The kinds a run can be, for a filter over runs: a page holds one page of
// runs, so the kinds present on it are not the kinds there are. Every model
// call is a run of one of these kinds.
export const RUN_KINDS = [
  'triage',
  'reply',
  'research',
  'summarize',
  'remember',
  'ingest',
  'recording',
  'recording_brief',
  'recording_terms',
  'dream',
  'schedule',
  'extract',
  'draft',
  'describe',
  'compact',
  // A question from a memory evaluation, answered and graded.
  'evaluate',
  // A survey: one run per page it asked, and one that combined them.
  'survey',
  // Work a turn handed to a run of its own.
  'subagent',
  // A tool called, or a question asked, by a program over MCP.
  'mcp',
  'goal',
  'background',
  'speak_first',
  'alert',
  'categorize',
  'statement_import',
  // A receipt read out of a message or an upload, recorded and matched.
  'read_receipt',
  // What a photo shows, written by the model when somebody looks at it.
  'describe_photo',
  // A whiteboard, notes or a document in a photo, written out as Markdown.
  'transcribe_photo_document',
  // A photo of a statement, read and its transactions added to the account.
  'statement_photo',
  'tax_document',
  // Paystubs and W-2s mailed to the tax document address, copied to be read.
  'tax_mail',
  // An item a skill's watch found -- mail, a transaction, a mention --
  // judged.
  'watch',
  // The daily look at bills, parcels, deadlines and coming events.
  'follow_up_sweep',
  // The weekly look at what is on near the person.
  'nearby',
  // A receipt matched against the shopping lists.
  'match_shopping',
  // A picture found for a shopping list item.
  'shopping_picture',
  // A pasted or photographed list read into items.
  'shopping_import',
  // The touch-ups and stories the person asked for in the journal.
  'journal',
]

// runKindLabel is a run's kind in the reader's words. A kind this dashboard
// has no words for, one a newer server added, is shown as the server names
// it: t() gives undefined for a key the catalog lacks.
export function runKindLabel(t: (key: Key) => string, kind: string): string {
  const label: string | undefined = t(`agent.runKinds.${kind}` as Key)
  return label || kind
}
