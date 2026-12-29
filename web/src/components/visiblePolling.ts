import { useEffect, useRef, useState } from 'react'

// useVisiblePolling runs load now and then every everyMS, only while the page
// is in view, and stops when the page unmounts. The answer is kept per
// resetKey: a new key shows nothing until its first answer. A new refreshKey
// reads again at once and keeps what was read until then. The error is
// cleared when the resetKey changes, and stays the same object until a
// read succeeds, so a computer that stays unreachable is said once.
export function useVisiblePolling<Answer>(
  load: () => Promise<Answer>,
  everyMS: number,
  resetKey: string,
  refreshKey = '',
): { data: Answer | null; error: unknown; reload: () => void } {
  const [entry, setEntry] = useState<{ key: string; value: Answer } | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [reloadCount, setReloadCount] = useState(0)
  const loadRef = useRef(load)
  loadRef.current = load
  // What failed for the last key says nothing of this one; a reload or a
  // refresh of the same key keeps it, so a failure is said once.
  const errorKey = useRef(resetKey)
  useEffect(() => {
    if (errorKey.current !== resetKey) {
      errorKey.current = resetKey
      setError(null)
    }
    let isStopped = false
    let isRunning = false
    // The first read is made even in a tab in the background, so the page
    // has something when it is looked at; only the repeats wait for it.
    let isRead = false
    const run = async () => {
      if (isRunning || (isRead && document.visibilityState !== 'visible')) return
      isRunning = true
      try {
        const value = await loadRef.current()
        if (isStopped) return
        setEntry((previous) =>
          previous && previous.key === resetKey && JSON.stringify(previous.value) === JSON.stringify(value)
            ? previous
            : { key: resetKey, value },
        )
        setError(null)
      } catch (caught) {
        if (!isStopped) setError((previous: unknown) => previous ?? caught)
      } finally {
        isRunning = false
        isRead = true
      }
    }
    void run()
    const timer = window.setInterval(() => void run(), everyMS)
    const onVisible = () => void run()
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      isStopped = true
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [everyMS, resetKey, refreshKey, reloadCount])
  return {
    data: entry && entry.key === resetKey ? entry.value : null,
    error,
    reload: () => setReloadCount((count) => count + 1),
  }
}
