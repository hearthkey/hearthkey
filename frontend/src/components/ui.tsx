import type { ComponentProps, ReactNode } from 'react'

/** Layout for the focused screens: sign in, setup, CLI authorization. */
export function AuthPanel({
  title,
  intro,
  children,
}: {
  title: string
  intro?: ReactNode
  children?: ReactNode
}) {
  return (
    <section className="mx-auto w-full max-w-sm pt-[8vh]">
      <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
      {intro ? <p className="mt-2 text-[15px] leading-relaxed text-stone-500">{intro}</p> : null}
      {children ? <div className="mt-8">{children}</div> : null}
    </section>
  )
}

export const inputClass =
  'block w-full rounded-md border border-stone-300 bg-white px-3 py-2 text-[15px] shadow-none outline-none focus:border-ember-600 focus:ring-2 focus:ring-ember-600/25 disabled:bg-stone-100 disabled:text-stone-500 dark:border-stone-700 dark:bg-stone-900 dark:disabled:bg-stone-800'

function Label({ label, hint }: { label: string; hint?: ReactNode }) {
  return (
    <>
      <span className="text-sm font-medium">{label}</span>
      {hint ? <span className="ml-2 text-sm text-stone-500">{hint}</span> : null}
    </>
  )
}

export function Field({
  label,
  hint,
  className = '',
  ...input
}: { label: string; hint?: ReactNode } & ComponentProps<'input'>) {
  return (
    <label className="block">
      <Label label={label} hint={hint} />
      <input {...input} className={`mt-1.5 ${inputClass} ${className}`} />
    </label>
  )
}

export function TextArea({
  label,
  hint,
  className = '',
  ...area
}: { label: string; hint?: ReactNode } & ComponentProps<'textarea'>) {
  return (
    <label className="block">
      <Label label={label} hint={hint} />
      <textarea {...area} className={`mt-1.5 ${inputClass} ${className}`} />
    </label>
  )
}

type Variant = 'primary' | 'secondary' | 'danger' | 'ghost'

export function Button({
  variant = 'primary',
  size = 'md',
  className = '',
  ...props
}: { variant?: Variant; size?: 'sm' | 'md' } & ComponentProps<'button'>) {
  const base =
    'inline-flex items-center justify-center gap-1.5 rounded-md font-medium whitespace-nowrap outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ember-600/40 disabled:opacity-50'
  const dims = size === 'sm' ? 'px-2.5 py-1 text-sm' : 'px-4 py-2 text-[15px]'
  const look = {
    primary: 'bg-ember-600 text-white hover:bg-ember-700 disabled:hover:bg-ember-600',
    secondary:
      'border border-stone-300 bg-white hover:bg-stone-100 dark:border-stone-700 dark:bg-stone-900 dark:hover:bg-stone-800',
    danger:
      'border border-red-300 text-red-700 hover:bg-red-50 dark:border-red-900 dark:text-red-400 dark:hover:bg-red-950',
    ghost: 'text-stone-600 hover:bg-stone-100 dark:text-stone-300 dark:hover:bg-stone-800',
  }[variant]
  return <button type="button" {...props} className={`${base} ${dims} ${look} ${className}`} />
}

/** An error the person can act on. */
export function Problem({ children }: { children: ReactNode }) {
  if (!children) return null
  return (
    <p role="alert" className="text-sm text-red-700 dark:text-red-400">
      {children}
    </p>
  )
}

/** A quiet confirmation that something happened. */
export function Notice({ children }: { children: ReactNode }) {
  if (!children) return null
  return (
    <p role="status" className="text-sm text-emerald-700 dark:text-emerald-400">
      {children}
    </p>
  )
}

/**
 * The hearth mark. `glow` makes it breathe slowly, used only while waiting on
 * a person's decision.
 */
export function Ember({ glow = false, size = 'sm' }: { glow?: boolean; size?: 'sm' | 'lg' }) {
  const dim = size === 'lg' ? 'size-4' : 'size-2.5'
  return (
    <span className="relative inline-flex items-center justify-center">
      {glow ? (
        <span className="absolute size-10 rounded-full bg-ember-500/30 blur-md motion-safe:animate-[breathe_2.8s_ease-in-out_infinite]" />
      ) : null}
      <span className={`relative inline-block ${dim} rounded-full bg-ember`} />
    </span>
  )
}

/** The row above a page's controls: what this page is, in a sentence or two. */
export function PageSummary({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="space-y-1">
      <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
      <p className="max-w-3xl text-[15px] leading-relaxed text-stone-500">{children}</p>
    </div>
  )
}

/** Table shell: the rows carry the page; the border is the only chrome. */
export function Table({ children }: { children: ReactNode }) {
  return (
    <div className="overflow-x-auto rounded-lg border border-stone-200 dark:border-stone-800">
      <table className="w-full text-[15px]">{children}</table>
    </div>
  )
}

export function Th({ children, className = '' }: { children?: ReactNode; className?: string }) {
  return (
    <th
      scope="col"
      className={`px-4 py-2.5 text-left text-xs font-medium tracking-wide text-stone-500 ${className}`}
    >
      {children}
    </th>
  )
}

export function Td({ children, className = '', ...props }: ComponentProps<'td'>) {
  return (
    <td {...props} className={`px-4 py-2.5 align-top ${className}`}>
      {children}
    </td>
  )
}

/** A key shown as its path in muted type and its last segment in full weight. */
export function KeyName({ path, name }: { path: string; name: string }) {
  return (
    <span className="font-mono text-[14px]">
      {path ? <span className="text-stone-400 dark:text-stone-500">{path}</span> : null}
      <span className="font-medium">{name}</span>
    </span>
  )
}
