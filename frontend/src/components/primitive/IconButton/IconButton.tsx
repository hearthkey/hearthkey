import type * as React from 'react';
import { mergeProps } from '@base-ui/react/merge-props';
import { useRender } from '@base-ui/react/use-render';
import { cva } from 'class-variance-authority';
import type { VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/cn';
import { Spinner } from '../Spinner';
import { Tooltip, TooltipContent, TooltipTrigger } from '../Tooltip';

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
          'border-primary bg-primary text-primary-foreground hover:bg-primary-hover data-popup-open:bg-primary-hover',
        outline:
          'border-border bg-container text-foreground hover:border-foreground/20 hover:bg-foreground/5 data-popup-open:bg-foreground/5',
        ghost:
          'border-transparent text-foreground hover:bg-foreground/5 data-popup-open:bg-foreground/5',
        'ghost-muted':
          'border-transparent text-accent hover:bg-foreground/5 hover:text-foreground data-popup-open:bg-foreground/5 data-popup-open:text-foreground',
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
);

type IconButtonProps = useRender.ComponentProps<'button'> &
  VariantProps<typeof iconButtonVariants> & {
    /** Icon-only controls need a name; it becomes the accessible label. */
    'aria-label': string;
    /** The hover hint, when the label is longer than a glance needs; the label otherwise. */
    tooltip?: React.ReactNode;
    isPending?: boolean;
    isDisabled?: boolean;
  };

function IconButton({
  className,
  variant,
  size,
  isPending = false,
  isDisabled = false,
  tooltip,
  render,
  ref,
  type = 'button',
  children,
  ...props
}: IconButtonProps) {
  const button = useRender({
    defaultTagName: 'button',
    render,
    ref,
    props: {
      'data-slot': 'icon-button',
      ...mergeProps<'button'>(props, {
        type: render ? undefined : type,
        'aria-busy': isPending || undefined,
        disabled: isDisabled || isPending || props.disabled,
        className: cn(iconButtonVariants({ variant, size, isPending }), className),
        children: (
          <>
            {children}
            {isPending ? (
              <Spinner aria-hidden size="xs" className="absolute text-foreground" />
            ) : null}
          </>
        ),
      }),
    },
  });
  return (
    <Tooltip>
      <TooltipTrigger render={button} />
      <TooltipContent>{tooltip ?? props['aria-label']}</TooltipContent>
    </Tooltip>
  );
}

export { IconButton, iconButtonVariants };
export type { IconButtonProps };
