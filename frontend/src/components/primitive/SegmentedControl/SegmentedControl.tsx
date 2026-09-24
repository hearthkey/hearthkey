import { Radio as RadioPrimitive } from '@base-ui/react/radio';
import { RadioGroup as RadioGroupPrimitive } from '@base-ui/react/radio-group';
import { cva } from 'class-variance-authority';
import type { VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/cn';

/**
 * A small row of mutually exclusive choices, shown side by side rather than in
 * a menu because both are worth reading at once (Allow or Forbid, Member or
 * Admin). It is a radio group underneath, so arrow keys move between the
 * choices and a screen reader announces it as one.
 */
function SegmentedControl({ className, ...props }: RadioGroupPrimitive.Props<string>) {
  return (
    <RadioGroupPrimitive
      data-slot="segmented-control"
      className={cn(
        'inline-flex w-fit items-center gap-0.5 rounded-md border border-border bg-container p-0.5',
        className,
      )}
      {...props}
    />
  );
}

const segmentVariants = cva(
  cn(
    'inline-flex cursor-pointer items-center justify-center gap-1.5 rounded-sm px-2.5 py-1',
    'text-sm font-medium whitespace-nowrap text-accent select-none',
    'transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none',
    'data-disabled:pointer-events-none data-disabled:opacity-50',
    '[&>svg]:pointer-events-none [&>svg]:size-3.5 [&>svg]:shrink-0',
  ),
  {
    variants: {
      tone: {
        default: 'data-checked:bg-foreground/10 data-checked:text-foreground',
        success: 'data-checked:bg-success/15 data-checked:text-success',
        danger: 'data-checked:bg-danger/15 data-checked:text-danger',
      },
    },
    defaultVariants: { tone: 'default' },
  },
);

type SegmentedControlItemProps = Omit<RadioPrimitive.Root.Props<string>, 'disabled'> &
  VariantProps<typeof segmentVariants> & { isDisabled?: boolean };

function SegmentedControlItem({
  className,
  tone,
  isDisabled,
  ...props
}: SegmentedControlItemProps) {
  return (
    <RadioPrimitive.Root
      data-slot="segmented-control-item"
      disabled={isDisabled}
      className={cn(segmentVariants({ tone }), className)}
      {...props}
    />
  );
}

export { SegmentedControl, SegmentedControlItem, segmentVariants };
export type { SegmentedControlItemProps };
