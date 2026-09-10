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

export function Field({
  label,
  hint,
  ...input
}: { label: string; hint?: string } & ComponentProps<'input'>) {
  return (
    <label className="block">
      <span className="text-sm font-medium">{label}</span>
      {hint ? <span className="ml-2 text-sm text-stone-500">{hint}</span> : null}
      <input
        {...input}
        className="mt-1.5 block w-full rounded-md border border-stone-300 bg-white px-3 py-2 text-[15px] shadow-none outline-none focus:border-ember-600 focus:ring-2 focus:ring-ember-600/25 dark:border-stone-700 dark:bg-stone-900"
      />
    </label>
  )
}

export function Button({
  variant = 'primary',
  className = '',
  ...props
}: { variant?: 'primary' | 'secondary' } & ComponentProps<'button'>) {
  const base =
    'inline-flex items-center justify-center rounded-md px-4 py-2 text-[15px] font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ember-600/40 disabled:opacity-50'
  const look =
    variant === 'primary'
      ? 'bg-ember-600 text-white hover:bg-ember-700 disabled:hover:bg-ember-600'
      : 'border border-stone-300 hover:bg-stone-100 dark:border-stone-700 dark:hover:bg-stone-800'
  return <button {...props} className={`${base} ${look} ${className}`} />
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
