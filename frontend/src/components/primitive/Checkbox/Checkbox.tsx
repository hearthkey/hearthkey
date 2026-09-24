import * as React from 'react';
import { Checkbox as CheckboxPrimitive } from '@base-ui/react/checkbox';
import { cva } from 'class-variance-authority';
import type { VariantProps } from 'class-variance-authority';
import { CheckIcon } from 'lucide-react';
import { cn } from '@/lib/cn';
import { Label } from '../Label';

const checkboxVariants = cva(
  cn(
    'flex shrink-0 cursor-pointer items-center justify-center rounded-sm border border-border bg-container text-primary-foreground',
    'outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring/50',
    'data-checked:border-primary data-checked:bg-primary',
    'data-disabled:cursor-not-allowed data-disabled:opacity-50',
  ),
  {
    variants: { size: { sm: 'size-4 [&>svg]:size-3', md: 'size-[18px] [&>svg]:size-3.5' } },
    defaultVariants: { size: 'md' },
  },
);

/** The wrapper: a plain row, or a pill that fills in when the box is ticked. */
const checkboxRowVariants = cva('inline-flex items-center gap-2', {
  variants: {
    variant: {
      default: '',
      chip: cn(
        'cursor-pointer rounded-full border border-border bg-container ps-1.5 pe-3 py-1 transition-colors',
        'hover:bg-container-hover has-[[data-checked]]:border-primary/40 has-[[data-checked]]:bg-primary/10',
        'has-[[data-disabled]]:pointer-events-none has-[[data-disabled]]:opacity-60',
      ),
    },
  },
  defaultVariants: { variant: 'default' },
});

type CheckboxProps = Omit<CheckboxPrimitive.Root.Props, 'disabled' | 'render'> &
  VariantProps<typeof checkboxVariants> &
  VariantProps<typeof checkboxRowVariants> & {
    /** The words beside the box. Without them the box needs an `aria-label`. */
    children?: React.ReactNode;
    isDisabled?: boolean;
    /** Classes for the row, so a caller can space a list of them. */
    rowClassName?: string;
  };

/**
 * A box and its label. `variant="chip"` is the pill the role editor ticks
 * actions with; the box is the same control either way, so the accessible
 * name, the keyboard and the focus ring do not change with the styling.
 */
function Checkbox({
  className,
  rowClassName,
  size,
  variant,
  children,
  isDisabled,
  id,
  ...props
}: CheckboxProps) {
  const generated = React.useId();
  const boxId = id ?? generated;
  return (
    <Label
      htmlFor={boxId}
      data-slot="checkbox-row"
      className={cn(checkboxRowVariants({ variant }), rowClassName)}
    >
      <CheckboxPrimitive.Root
        id={boxId}
        data-slot="checkbox"
        disabled={isDisabled}
        className={cn(checkboxVariants({ size }), className)}
        {...props}
      >
        <CheckboxPrimitive.Indicator data-slot="checkbox-indicator" className="flex">
          <CheckIcon strokeWidth={3} />
        </CheckboxPrimitive.Indicator>
      </CheckboxPrimitive.Root>
      {children ? <span className="min-w-0 font-normal">{children}</span> : null}
    </Label>
  );
}

export { Checkbox, checkboxVariants };
export type { CheckboxProps };
