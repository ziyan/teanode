import { useSyncExternalStore } from 'react'

const emptyDraft = { text: '', choices: [] as number[], isBusy: false, isReplying: false }
const listeners = new Set<() => void>()
let drafts = new Map<string, typeof emptyDraft>()

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}

export function forgetQuestionDrafts() {
  // A late answer must finish against the old sign-in.
  drafts.clear()
  drafts = new Map()
  listeners.forEach((listener) => listener())
}

// A row, the project card and the dialog can all show the same question.
export function useQuestionDraft(key: string) {
  const current = drafts
  const read = () => current.get(key) ?? emptyDraft
  const draft = useSyncExternalStore(subscribe, read)
  const update = (changes: Partial<typeof emptyDraft>) => {
    current.set(key, { ...read(), ...changes })
    listeners.forEach((listener) => listener())
  }
  const clear = () => {
    current.delete(key)
    listeners.forEach((listener) => listener())
  }
  return { draft, update, clear }
}
