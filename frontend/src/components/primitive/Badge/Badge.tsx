import * as React from 'react'
import { Slot } from '@radix-ui/react-slot'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/cn'

const badgeVariants = cva(
  cn(
    'inline-flex w-fit shrink-0 items-center gap-1 rounded-sm border px-1.5 py-0.5 align-middle text-xs whitespace-nowrap select-none',
    '[&>svg]:pointer-events-none [&>svg]:size-3 [&>svg]:shrink-0',
  ),
  {
    variants: {
      variant: {
        default: 'border-label bg-label text-background',
        outline: 'border-border text-accent',
        shaded: 'border-transparent bg-border text-foreground/70',
        code: 'border-transparent bg-foreground/5 font-mono text-[13px] text-foreground',
        success: 'border-success/10 bg-success/15 text-success',
        warning: 'border-warning/10 bg-warning/15 text-warning',
        danger: 'border-danger/10 bg-danger/15 text-danger',
        info: 'border-info/10 bg-info/15 text-info',
      },
      isTruncatable: { true: 'min-w-0 whitespace-normal [&>span]:truncate' },
    },
    defaultVariants: { variant: 'default' },
  },
)

type BadgeProps = React.ComponentProps<'span'> &
  VariantProps<typeof badgeVariants> & { asChild?: boolean }

function Badge({ className, variant, isTruncatable, asChild = false, ...props }: BadgeProps) {
  const Comp = asChild ? Slot : 'span'
  return (
    <Comp
      data-slot="badge"
      className={cn(badgeVariants({ variant, isTruncatable }), className)}
      {...props}
    />
  )
}

export { Badge, type BadgeProps, badgeVariants }
