import { useEffect, useRef, type ReactNode } from 'react'
import { Button, Problem } from './ui'

/**
 * A modal on the native dialog element, so Escape, focus containment and the
 * backdrop come from the browser. `onClose` is called for Escape and the
 * backdrop, unless `locked`.
 */
export function Dialog({
  open,
  onClose,
  title,
  locked = false,
  children,
}: {
  open: boolean
  onClose: () => void
  title: string
  locked?: boolean
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    const el = ref.current
    if (!el) return
    if (open && !el.open) el.showModal()
    else if (!open && el.open) el.close()
  }, [open])

  return (
    <dialog
      ref={ref}
      onCancel={(e) => {
        e.preventDefault()
        if (!locked) onClose()
      }}
      onClick={(e) => {
        if (!locked && e.target === e.currentTarget) onClose()
      }}
      className="m-auto w-full max-w-md rounded-xl border border-stone-200 bg-white p-0 text-stone-900 shadow-xl backdrop:bg-stone-900/40 dark:border-stone-700 dark:bg-stone-900 dark:text-stone-100"
    >
      {open ? (
        <div className="p-6">
          <h2 className="text-lg font-semibold tracking-tight">{title}</h2>
          <div className="mt-4">{children}</div>
        </div>
      ) : null}
    </dialog>
  )
}

/** A yes-or-no question before something that cannot be undone. */
export function ConfirmDialog({
  open,
  onClose,
  onConfirm,
  title,
  confirmLabel,
  pending,
  error,
  children,
}: {
  open: boolean
  onClose: () => void
  onConfirm: () => void
  title: string
  confirmLabel: string
  pending?: boolean
  error?: unknown
  children: ReactNode
}) {
  return (
    <Dialog open={open} onClose={onClose} title={title}>
      <div className="space-y-4 text-[15px] leading-relaxed text-stone-600 dark:text-stone-300">
        {children}
        <Problem>{error instanceof Error ? error.message : null}</Problem>
        <div className="flex justify-end gap-2 pt-1">
          <Button variant="secondary" onClick={onClose} disabled={pending}>
            Cancel
          </Button>
          <Button variant="danger" onClick={onConfirm} disabled={pending} autoFocus>
            {pending ? 'Working…' : confirmLabel}
          </Button>
        </div>
      </div>
    </Dialog>
  )
}
