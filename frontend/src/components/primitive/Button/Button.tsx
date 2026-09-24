import { mergeProps } from '@base-ui/react/merge-props';
import { useRender } from '@base-ui/react/use-render';
import { cva } from 'class-variance-authority';
import type { VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/cn';
import { Spinner } from '../Spinner';

const buttonVariants = cva(
  cn(
    'relative inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-md border whitespace-nowrap select-none',
    'text-sm font-medium transition-colors outline-0 focus-visible:ring-2 focus-visible:ring-ring/50',
    'disabled:pointer-events-none disabled:opacity-50 [&>svg]:pointer-events-none [&>svg]:shrink-0',
  ),
  {
    variants: {
      variant: {
        primary:
          'border-primary bg-primary text-primary-foreground hover:border-primary-hover hover:bg-primary-hover data-popup-open:bg-primary-hover',
        outline:
          'border-border bg-container text-foreground hover:border-foreground/20 hover:bg-foreground/5 data-popup-open:bg-foreground/5',
        ghost:
          'border-transparent text-foreground hover:bg-foreground/5 data-popup-open:bg-foreground/5',
        'ghost-muted':
          'border-transparent text-accent hover:bg-foreground/5 hover:text-foreground data-popup-open:text-foreground',
        danger:
          'border-danger/30 bg-danger/5 text-danger hover:border-danger/50 hover:bg-danger/10 data-popup-open:bg-danger/10',
      },
      size: {
        xs: 'h-7 gap-1.5 rounded-sm px-2 text-xs [&>svg]:size-3',
        sm: 'h-8 px-2.5 text-sm [&>svg]:size-3.5',
        md: 'h-9 px-3 text-sm [&>svg]:size-4',
        lg: 'h-10 px-4 text-[15px] [&>svg]:size-4',
      },
      isPending: { true: 'text-transparent' },
      isFullWidth: { true: 'w-full', false: 'w-fit' },
    },
    defaultVariants: { variant: 'outline', size: 'md', isFullWidth: false },
  },
);

type ButtonProps = useRender.ComponentProps<'button'> &
  VariantProps<typeof buttonVariants> & {
    isPending?: boolean;
    isFullWidth?: boolean;
    isDisabled?: boolean;
  };

/**
 * The one button. `render={<a />}` (or a router Link) keeps the styling and
 * behaviour on another element; the props are merged onto it.
 */
function Button({
  className,
  variant,
  size,
  isPending = false,
  isFullWidth = false,
  isDisabled = false,
  render,
  ref,
  type = 'button',
  children,
  ...props
}: ButtonProps) {
  return useRender({
    defaultTagName: 'button',
    render,
    ref,
    props: {
      'data-slot': 'button',
      'data-variant': variant ?? 'outline',
      ...mergeProps<'button'>(props, {
        type: render ? undefined : type,
        'aria-busy': isPending || undefined,
        disabled: isDisabled || isPending || props.disabled,
        className: cn(buttonVariants({ variant, size, isPending, isFullWidth }), className),
        children: (
          <>
            {children}
            {isPending ? (
              <Spinner
                aria-hidden
                size="xs"
                className={cn(
                  'absolute',
                  variant === 'primary' ? 'text-primary-foreground' : 'text-foreground',
                )}
              />
            ) : null}
          </>
        ),
      }),
    },
  });
}

export { Button, buttonVariants };
export type { ButtonProps };
