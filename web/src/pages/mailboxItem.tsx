import { Navigate, useParams, useSearchParams } from 'react-router-dom'

import { MailboxThreadView, graphql } from '../api'
import { ErrorMessage, Loading } from '../components/common'
import { useQuery } from '../components/useQuery'
import { useTranslation } from '../i18n/i18n'

// What the address needs of a conversation: where each of its messages is
// now, which is all that tells a link made before a move where to go.
const ITEM_FOLDER = `
  query ($itemId: String, $threadId: String) {
    GetMailboxThread(itemId: $itemId, threadId: $threadId) {
      threadId
      items { folderId item { id folderId } }
    }
  }`

// NO_ITEM is the item segment of an address that names a conversation alone.
export const NO_ITEM = '-'

// MailboxItemPage opens a message where it is. A reference to a message holds
// its item id and its conversation's id; moving the message gives it a new
// item id and keeps the conversation's, so the address /mailbox/item/ITEM?thread=THREAD
// is read through the server, which finds the conversation by its id when the
// item is gone, and replaced with the address of the message in its own
// folder. A conversation whose item is gone opens at its newest message.
export function MailboxItemPage() {
  const { itemId } = useParams()
  const [searchParams] = useSearchParams()
  const threadId = searchParams.get('thread') ?? undefined
  const wantedItemId = itemId && itemId !== NO_ITEM ? itemId : undefined
  const { t } = useTranslation()
  const found = useQuery(
    () =>
      graphql<{ GetMailboxThread: Pick<MailboxThreadView, 'threadId' | 'items'> | null }>(ITEM_FOLDER, {
        itemId: wantedItemId,
        threadId,
      }),
    [wantedItemId, threadId],
    { refresh: false },
  )
  if (found.loading) return <Loading />
  const entries = found.data?.GetMailboxThread?.items ?? []
  if (found.error || entries.length === 0) {
    // Not found is the server's answer for a message that is gone, or is
    // somebody else's, and is told as it is.
    return found.error ? <ErrorMessage error={found.error} /> : <p className="muted">{t('common.notFound')}</p>
  }
  // Newest first, as the server sends them.
  const entry = entries.find((candidate) => candidate.item.id === wantedItemId) ?? entries[0]
  return <Navigate to={`/mailbox/${entry.folderId}/${entry.item.id}`} replace />
}
