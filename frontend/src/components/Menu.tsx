import { useEffect, useRef, useState, type ReactNode } from 'react'

/** A small dropdown anchored to its trigger. Closes on Escape, outside clicks and any choice. */
export function Menu({
  trigger,
  label,
  children,
}: {
  trigger: ReactNode
  /** Accessible name when the trigger is an icon. */
  label?: string
  children: ReactNode
}) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    function onDown(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={label}
        onClick={() => setOpen((o) => !o)}
        className="inline-flex items-center rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ember-600/40"
      >
        {trigger}
      </button>
      {open ? (
        <div
          role="menu"
          onClick={() => setOpen(false)}
          className="absolute right-0 z-30 mt-1 min-w-52 overflow-hidden rounded-lg border border-stone-200 bg-white py-1 text-sm shadow-lg dark:border-stone-700 dark:bg-stone-900"
        >
          {children}
        </div>
      ) : null}
    </div>
  )
}

export function MenuItem({
  onSelect,
  children,
  tone = 'normal',
}: {
  onSelect: () => void
  children: ReactNode
  tone?: 'normal' | 'danger'
}) {
  const color =
    tone === 'danger' ? 'text-red-700 dark:text-red-400' : 'text-stone-800 dark:text-stone-200'
  return (
    <button
      type="button"
      role="menuitem"
      onClick={onSelect}
      className={`block w-full px-3 py-1.5 text-left hover:bg-stone-100 dark:hover:bg-stone-800 ${color}`}
    >
      {children}
    </button>
  )
}

export function MenuRule() {
  return <div role="separator" className="my-1 border-t border-stone-200 dark:border-stone-700" />
}
