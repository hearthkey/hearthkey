import { useId } from 'react'
import { cn } from '@/lib/cn'
import { markAspect, markGradient, markPath, markViewBox } from './mark'

const heights = { sm: 16, lg: 28 } as const

/**
 * The hearth mark: the Hearthkey key, drawn inline from the generated brand
 * path (`pnpm brand`). Solid brand orange by default, `variant="gradient"` for
 * the ember gradient. `glow` makes it breathe slowly, used only while waiting
 * on a person's decision.
 */
function Ember({
  glow = false,
  size = 'sm',
  variant = 'solid',
  className,
}: {
  glow?: boolean
  size?: 'sm' | 'lg'
  variant?: 'solid' | 'gradient'
  className?: string
}) {
  const gradientId = useId()
  const height = heights[size]
  return (
    <span
      data-slot="ember"
      className={cn('relative inline-flex items-center justify-center', className)}
    >
      {glow ? (
        <span
          className={cn(
            'absolute rounded-full bg-ember-500/30 blur-md motion-safe:animate-[breathe_2.8s_ease-in-out_infinite]',
            size === 'lg' ? 'size-16' : 'size-8',
          )}
        />
      ) : null}
      <svg
        viewBox={markViewBox}
        aria-hidden
        focusable="false"
        className={cn('relative block', variant === 'solid' && 'fill-current text-ember')}
        style={{ height, width: Math.round(height * markAspect) }}
      >
        {variant === 'gradient' ? (
          <defs>
            <linearGradient
              id={gradientId}
              gradientUnits="userSpaceOnUse"
              x1={markGradient.x1}
              y1={markGradient.y1}
              x2={markGradient.x2}
              y2={markGradient.y2}
            >
              {markGradient.stops.map((s) => (
                <stop key={s.offset} offset={s.offset} stopColor={s.color} />
              ))}
            </linearGradient>
          </defs>
        ) : null}
        <path
          fillRule="evenodd"
          d={markPath}
          fill={variant === 'gradient' ? `url(#${gradientId})` : undefined}
        />
      </svg>
    </span>
  )
}

export { Ember }
