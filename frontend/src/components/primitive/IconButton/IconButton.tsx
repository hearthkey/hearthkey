import * as React from 'react'
import { Slot } from '@radix-ui/react-slot'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/cn'
import { Spinner } from '../Spinner'

const iconButtonVariants = cva(
  cn(
    'relative inline-flex shrink-0 cursor-pointer items-center justify-center rounded-md border whitespace-nowrap select-none',
    'transition-colors outline-0 focus-visible:ring-2 focus-visible:ring-ring/50',
    'disabled:pointer-events-none disabled:opacity-50 [&>svg]:pointer-events-none [&>svg]:shrink-0',
  ),
  {
    variants: {
      variant: {
        primary:
          'border-primary bg-primary text-primary-foreground hover:bg-primary-hover data-[state=open]:bg-primary-hover',
        outline:
          'border-border bg-container text-foreground hover:border-foreground/20 hover:bg-foreground/5 data-[state=open]:bg-foreground/5',
        ghost:
          'border-transparent text-foreground hover:bg-foreground/5 data-[state=open]:bg-foreground/5',
        'ghost-muted':
          'border-transparent text-accent hover:bg-foreground/5 hover:text-foreground data-[state=open]:bg-foreground/5 data-[state=open]:text-foreground',
        danger: 'border-danger/30 bg-danger/5 text-danger hover:bg-danger/10',
      },
      size: {
        xs: 'size-7 rounded-sm [&>svg]:size-3.5',
        sm: 'size-8 [&>svg]:size-4',
        md: 'size-9 [&>svg]:size-4',
        lg: 'size-10 [&>svg]:size-5',
      },
      isPending: { true: 'text-transparent' },
    },
    defaultVariants: { variant: 'outline', size: 'md' },
  },
)

type IconButtonProps = React.ComponentProps<'button'> &
  VariantProps<typeof iconButtonVariants> & {
    /** Icon-only controls need a name; it becomes the accessible label. */
    'aria-label': string
    isPending?: boolean
    isDisabled?: boolean
    asChild?: boolean
  }

function IconButton({
  className,
  variant,
  size,
  isPending = false,
  isDisabled = false,
  asChild = false,
  type = 'button',
  children,
  ...props
}: IconButtonProps) {
  const Comp = asChild ? Slot : 'button'
  return (
    <Comp
      data-slot="icon-button"
      type={asChild ? undefined : type}
      aria-busy={isPending || undefined}
      disabled={isDisabled || isPending}
      className={cn(iconButtonVariants({ variant, size, isPending }), className)}
      {...props}
    >
      {asChild ? (
        children
      ) : (
        <>
          {children}
          {isPending ? (
            <Spinner aria-hidden size="xs" className="absolute text-foreground" />
          ) : null}
        </>
      )}
    </Comp>
  )
}

export { IconButton, type IconButtonProps, iconButtonVariants }
