import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { graphql } from '../api'
import { MailboxItemPage } from './mailboxItem'

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  graphql: vi.fn(),
}))
vi.mock('../i18n/i18n', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}))
const toast = vi.hoisted(() => ({ done: vi.fn(), failed: vi.fn(), failure: vi.fn() }))
vi.mock('../components/toast', () => ({ useToast: () => toast }))
const execute = vi.mocked(graphql)

function Where() {
  const location = useLocation()
  return <p>at {location.pathname}</p>
}

function open(address: string) {
  render(
    <MemoryRouter initialEntries={[address]}>
      <Routes>
        <Route path="/mailbox/item/:itemId" element={<MailboxItemPage />} />
        <Route path="*" element={<Where />} />
      </Routes>
    </MemoryRouter>,
  )
}

beforeEach(() => execute.mockReset())
afterEach(cleanup)

it('replaces the address with the message in the folder it is in', async () => {
  execute.mockResolvedValue({
    GetMailboxThread: {
      threadId: 'thread1',
      items: [
        { folderId: 'folder-inbox', item: { id: 'newer', folderId: 'folder-inbox' } },
        { folderId: 'folder-archive', item: { id: 'item1', folderId: 'folder-archive' } },
      ],
    },
  })
  open('/mailbox/item/item1?thread=thread1')
  expect(await screen.findByText('at /mailbox/folder-archive/item1')).toBeTruthy()
  expect(execute.mock.calls[0][1]).toEqual({ itemId: 'item1', threadId: 'thread1' })
})

// The message was moved: its old item id is gone and the conversation's id
// finds it, so the newest message of the conversation opens.
it('opens the newest message of the conversation when the item is gone', async () => {
  execute.mockResolvedValue({
    GetMailboxThread: {
      threadId: 'thread1',
      items: [{ folderId: 'folder-archive', item: { id: 'moved1', folderId: 'folder-archive' } }],
    },
  })
  open('/mailbox/item/gone1?thread=thread1')
  expect(await screen.findByText('at /mailbox/folder-archive/moved1')).toBeTruthy()
})

it('reads a conversation named alone', async () => {
  execute.mockResolvedValue({
    GetMailboxThread: {
      threadId: 'thread1',
      items: [{ folderId: 'folder-sent', item: { id: 'sent1', folderId: 'folder-sent' } }],
    },
  })
  open('/mailbox/item/-?thread=thread1')
  expect(await screen.findByText('at /mailbox/folder-sent/sent1')).toBeTruthy()
  expect(execute.mock.calls[0][1]).toEqual({ itemId: undefined, threadId: 'thread1' })
})

// The failure is said in a toast, as everywhere in the dashboard.
it('says so when the message is nowhere to be found', async () => {
  execute.mockRejectedValueOnce(new Error('not found'))
  open('/mailbox/item/gone1')
  await waitFor(() => expect(toast.failed).toHaveBeenCalledWith('not found'))
})
