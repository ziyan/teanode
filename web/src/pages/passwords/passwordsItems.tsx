import { useEffect, useMemo, useState } from 'react'

import { useBreadcrumbDetail } from '../../components/breadcrumb'
import { ConfirmDialog } from '../../components/dialog'
import { LockIcon } from '../../components/icons'
import { Select } from '../../components/select'
import { SettingsSection } from '../../components/settingsList'
import { useToast } from '../../components/toast'
import { useTranslation } from '../../i18n/i18n'
import { ITEM_KINDS, ItemKind } from '../../passwords/fields'
import { useFailureToast } from './passwordsErrors'
import { FinishSharingDialog } from './passwordsFinishSharing'
import { PasswordsEditor } from './passwordsEditor'
import { PasswordsItemView } from './passwordsItemView'
import {
  filterItems,
  foldersOf,
  ItemFilter,
  KIND_PLURAL_WORDS,
  KIND_WORDS,
  NO_FOLDER,
  PasswordsList,
} from './passwordsList'
import { PasswordItem } from './passwordsProtocol'
import { FinishSharingPlan, passwordsSession, usePasswordsSession } from './passwordsSession'

// The unlocked Items tab: the list with its search and filters, or one item,
// with the editor over either. Which item, the editor, the kind and Recently
// deleted are in the address. The search text and the folder name are
// decrypted values, so they stay in this component's state: the address ends up
// in browser history and in the server's request logs.

export type ChangeParameters = (changes: Record<string, string | null>, options?: { replace?: boolean }) => void

function isItemKind(text: string | null): text is ItemKind {
  return (ITEM_KINDS as readonly (string | null)[]).includes(text)
}

export function PasswordsItems({
  parameters,
  changeParameters,
}: {
  parameters: URLSearchParams
  changeParameters: ChangeParameters
}) {
  const { t, plural } = useTranslation()
  const toast = useToast()
  const reportFailure = useFailureToast()
  const snapshot = usePasswordsSession()
  const [isChoosingKind, setIsChoosingKind] = useState(false)
  const [search, setSearch] = useState('')
  const [folder, setFolder] = useState('')
  // itemToPurge is the deleted item the person asked to delete for good, until
  // they confirm or leave.
  const [itemToPurge, setItemToPurge] = useState<PasswordItem | null>(null)
  const [isPurging, setIsPurging] = useState(false)
  // finishProgress is how many of the waiting items are done while the person's
  // one tap on Finish sharing is running, or null when it is not.
  const [finishProgress, setFinishProgress] = useState<{ doneCount: number; totalCount: number } | null>(null)
  // The items the dialog asks the person to confirm finishing, until they do.
  const [itemIdsToConfirm, setItemIdsToConfirm] = useState<string[] | null>(null)

  const filter: ItemFilter = {
    search,
    itemKind: isItemKind(parameters.get('kind')) ? (parameters.get('kind') as ItemKind) : '',
    folder,
    isAgentOnly: parameters.get('agent') === '1',
    isDeleted: parameters.get('deleted') === '1',
  }
  const itemId = parameters.get('item')
  const newKind = parameters.get('new')
  const item = itemId ? (snapshot.items.find((candidate) => candidate.id === itemId) ?? null) : null
  const isEditing = parameters.get('edit') === '1' && item !== null && item.isOwnedByMe && !item.isUnreadable

  // The trail and the tab title name the kind ("Login"), never the item: a
  // title is kept in the browser's history and sync, and the extension sends
  // the title of the tab it is attached to to the server.
  useBreadcrumbDetail(item ? t(KIND_WORDS[item.itemKind]) : null)

  // A link to an item that is gone (deleted for good, or no longer shared) is
  // taken out of the address once the items are read, and the person is told.
  const isItemGone = itemId !== null && snapshot.hasLoadedItems && item === null
  useEffect(() => {
    if (!isItemGone) return
    toast.failed(t('passwords.itemNotFound'))
    changeParameters({ item: null, edit: null }, { replace: true })
    // Once per link found stale.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isItemGone, itemId])

  const folders = useMemo(
    () => foldersOf(snapshot.items.filter((candidate) => candidate.isOwnedByMe)),
    [snapshot.items],
  )
  const shownItems = useMemo(
    () => filterItems(snapshot.items, filter),
    // The filter is built from the address and the state each render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [snapshot.items, filter.search, filter.itemKind, filter.folder, filter.isAgentOnly, filter.isDeleted],
  )

  function addressOf(openedItemId: string): string {
    const written = new URLSearchParams(parameters)
    written.set('item', openedItemId)
    written.delete('page')
    return `?${written.toString()}`
  }

  function lockNow() {
    passwordsSession.lock()
    toast.done(t('passwords.lockedNow'))
  }

  async function purge() {
    if (itemToPurge === null) return
    setIsPurging(true)
    try {
      await passwordsSession.purgeItem(itemToPurge.id)
      toast.done(t('passwords.itemPurged', { name: itemToPurge.fields.name }))
      setItemToPurge(null)
    } catch (failure) {
      reportFailure(failure, t('passwords.purgeFailed'))
    } finally {
      setIsPurging(false)
    }
  }

  // finishAll finishes the sharing of the items the person confirmed (the
  // dialog lists who gets a key first), and says how many it finished.
  async function finishAll(plan: FinishSharingPlan) {
    if (finishProgress !== null) return
    setItemIdsToConfirm(null)
    setFinishProgress({ doneCount: 0, totalCount: plan.items.length })
    try {
      const { finishedCount, failedCount } = await passwordsSession.finishAllSharing(plan, (doneCount, totalCount) =>
        setFinishProgress({ doneCount, totalCount }),
      )
      if (finishedCount > 0) {
        toast.done(plural(finishedCount, { one: 'passwords.finishAllDoneOne', other: 'passwords.finishAllDone' }))
      }
      if (failedCount > 0) {
        toast.failed(plural(failedCount, { one: 'passwords.finishAllFailedOne', other: 'passwords.finishAllFailed' }))
      }
    } catch (failure) {
      reportFailure(failure, t('passwords.finishSharingFailed'))
    } finally {
      setFinishProgress(null)
    }
  }

  async function restore(restored: PasswordItem) {
    try {
      await passwordsSession.restoreItem(restored.id)
      toast.done(t('passwords.itemRestored', { name: restored.fields.name }))
    } catch (failure) {
      reportFailure(failure, t('passwords.restoreFailed'))
    }
  }

  const kindOptions = [
    { value: '', label: t('passwords.kindAll') },
    ...ITEM_KINDS.map((itemKind) => ({ value: itemKind, label: t(KIND_PLURAL_WORDS[itemKind]) })),
  ]
  const agentOptions = [
    { value: '', label: t('passwords.agentFilterAll') },
    { value: '1', label: t('passwords.agentFilterAgent') },
  ]
  const folderOptions = [
    { value: '', label: t('passwords.folderAll') },
    { value: NO_FOLDER, label: t('passwords.folderNone') },
    ...folders.map((folder) => ({ value: folder, label: folder })),
  ]

  return (
    <>
      {item === null && (
        <SettingsSection card>
          {!filter.isDeleted && (snapshot.itemIdsToFinish.length > 0 || snapshot.hasMoreWaiting) && (
            <div className="passwords-finish-all">
              {snapshot.itemIdsToFinish.length > 0 && (
                <div className="page-actions">
                  <button
                    type="button"
                    disabled={finishProgress !== null}
                    onClick={() => setItemIdsToConfirm([...snapshot.itemIdsToFinish])}
                  >
                    {finishProgress === null
                      ? plural(snapshot.itemIdsToFinish.length, {
                          one: 'passwords.finishAllOne',
                          other: 'passwords.finishAll',
                        })
                      : t('passwords.finishAllProgress', {
                          doneCount: finishProgress.doneCount,
                          totalCount: finishProgress.totalCount,
                        })}
                  </button>
                </div>
              )}
              {snapshot.hasMoreWaiting && <p className="muted">{t('passwords.moreWaiting')}</p>}
            </div>
          )}
          <div className="passwords-toolbar">
            <input
              type="search"
              className="passwords-search"
              aria-label={t('passwords.search')}
              placeholder={t('passwords.search')}
              value={filter.search}
              onChange={(event) => setSearch(event.target.value)}
            />
            <Select
              value={filter.itemKind}
              label={t('passwords.kindFilter')}
              options={kindOptions}
              onChange={(value) => changeParameters({ kind: value || null, page: null })}
            />
            <Select
              value={filter.isAgentOnly ? '1' : ''}
              label={t('passwords.agentFilter')}
              options={agentOptions}
              onChange={(value) => changeParameters({ agent: value || null, page: null })}
            />
            {folders.length > 0 && (
              <Select
                value={filter.folder}
                label={t('passwords.folderFilter')}
                options={folderOptions}
                onChange={setFolder}
              />
            )}
          </div>
          <div className="page-actions">
            <button type="button" className="primary" onClick={() => setIsChoosingKind(true)}>
              {t('passwords.new')}
            </button>
            <button
              type="button"
              aria-pressed={filter.isDeleted}
              onClick={() => changeParameters({ deleted: filter.isDeleted ? null : '1', page: null })}
            >
              {t('passwords.recentlyDeleted')}
            </button>
            <button type="button" onClick={lockNow}>
              <LockIcon size={16} /> {t('passwords.lock')}
            </button>
          </div>
          {filter.isDeleted && <p className="muted">{t('passwords.deletedBody')}</p>}
          {!snapshot.hasLoadedItems ? (
            <p className="muted">{t('common.loading')}</p>
          ) : (
            <PasswordsList
              items={shownItems}
              hasAnyItems={snapshot.items.some((candidate) => (candidate.deletedAt !== null) === filter.isDeleted)}
              filter={filter}
              addressOf={addressOf}
              onRestore={(restored) => void restore(restored)}
              onPurge={setItemToPurge}
            />
          )}
        </SettingsSection>
      )}

      {item !== null && (
        <PasswordsItemView
          key={item.id}
          item={item}
          onBack={() => changeParameters({ item: null, edit: null })}
          onEdit={() => changeParameters({ edit: '1' })}
        />
      )}

      {itemIdsToConfirm !== null && (
        <FinishSharingDialog
          itemIds={itemIdsToConfirm}
          onClose={() => setItemIdsToConfirm(null)}
          onConfirm={(plan) => void finishAll(plan)}
        />
      )}

      {itemToPurge !== null && (
        <ConfirmDialog
          title={t('passwords.purgeTitle', { name: itemToPurge.fields.name })}
          body={t('passwords.purgeBody')}
          confirmLabel={t('passwords.deleteForever')}
          busy={isPurging}
          onClose={() => setItemToPurge(null)}
          onConfirm={() => void purge()}
        />
      )}

      {isChoosingKind && (
        <ConfirmDialog
          title={t('passwords.newTitle')}
          destructive={false}
          body={
            <div className="passwords-new-kinds">
              {ITEM_KINDS.map((itemKind) => (
                <button
                  key={itemKind}
                  type="button"
                  onClick={() => {
                    setIsChoosingKind(false)
                    changeParameters({ new: itemKind, item: null, edit: null })
                  }}
                >
                  {t(KIND_WORDS[itemKind])}
                </button>
              ))}
            </div>
          }
          onClose={() => setIsChoosingKind(false)}
        />
      )}

      {isItemKind(newKind) && (
        <PasswordsEditor
          itemKind={newKind}
          existing={null}
          folders={folders}
          onSaved={(saved) => changeParameters({ new: null, item: saved.id })}
          onClose={() => changeParameters({ new: null })}
        />
      )}
      {isEditing && item !== null && (
        <PasswordsEditor
          key={item.id}
          itemKind={item.itemKind}
          existing={item}
          folders={folders}
          onSaved={() => changeParameters({ edit: null })}
          onClose={() => changeParameters({ edit: null })}
        />
      )}
    </>
  )
}
