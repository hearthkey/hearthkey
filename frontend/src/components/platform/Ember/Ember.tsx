import { cn } from '@/lib/cn'

/**
 * The hearth mark. `glow` makes it breathe slowly, used only while waiting on
 * a person's decision.
 */
function Ember({
  glow = false,
  size = 'sm',
  className,
}: {
  glow?: boolean
  size?: 'sm' | 'lg'
  className?: string
}) {
  return (
    <span
      data-slot="ember"
      className={cn('relative inline-flex items-center justify-center', className)}
    >
      {glow ? (
        <span className="absolute size-10 rounded-full bg-ember-500/30 blur-md motion-safe:animate-[breathe_2.8s_ease-in-out_infinite]" />
      ) : null}
      <span
        className={cn(
          'relative inline-block rounded-full bg-ember',
          size === 'lg' ? 'size-4' : 'size-2.5',
        )}
      />
    </span>
  )
}

export { Ember }
