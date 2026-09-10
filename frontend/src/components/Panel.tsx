import { useEffect, type ReactNode } from 'react'
import { Button } from './ui'

/**
 * The side panel: edits happen beside the table, not on another page. Escape
 * and the scrim close it unless `locked` (a secret shown once must be
 * dismissed by its own button).
 */
export function Panel({
  open,
  onClose,
  title,
  locked = false,
  children,
}: {
  open: boolean
  onClose: () => void
  title: ReactNode
  locked?: boolean
  children: ReactNode
}) {
  useEffect(() => {
    if (!open || locked) return
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, locked, onClose])

  if (!open) return null
  return (
    <div className="fixed inset-0 z-20 flex justify-end">
      <div
        className="flex-1 bg-stone-900/30"
        onClick={locked ? undefined : onClose}
        aria-hidden="true"
      />
      <aside
        role="dialog"
        aria-modal="true"
        className="flex h-full w-full max-w-lg flex-col overflow-y-auto border-l border-stone-200 bg-white shadow-2xl motion-safe:animate-[slide-in_160ms_ease-out] dark:border-stone-800 dark:bg-stone-950"
      >
        <div className="flex items-start gap-3 px-6 pt-5">
          <h2 className="min-w-0 flex-1 text-lg font-semibold tracking-tight break-all">{title}</h2>
          {locked ? null : (
            <Button variant="ghost" size="sm" onClick={onClose} aria-label="Close">
              ✕
            </Button>
          )}
        </div>
        <div className="flex-1 px-6 py-5">{children}</div>
      </aside>
    </div>
  )
}
