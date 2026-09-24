import { Radio } from '@base-ui/react/radio';
import { RadioGroup as RadioGroupPrimitive } from '@base-ui/react/radio-group';
import { cn } from '@/lib/cn';

type RadioGroupProps<Value> = RadioGroupPrimitive.Props<Value>;

/** A set of mutually exclusive choices, stacked. Wrap each `RadioGroupItem` in a `<label>`. */
function RadioGroup<Value>({ className, ...props }: RadioGroupProps<Value>) {
  return (
    <RadioGroupPrimitive
      data-slot="radio-group"
      className={cn('flex flex-col gap-3', className)}
      {...props}
    />
  );
}

type RadioGroupItemProps<Value> = Radio.Root.Props<Value>;

/** One choice's circle. */
function RadioGroupItem<Value>({ className, ...props }: RadioGroupItemProps<Value>) {
  return (
    <Radio.Root
      data-slot="radio-group-item"
      className={cn(
        'mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border border-border bg-container outline-none',
        'data-checked:border-primary',
        'focus-visible:ring-2 focus-visible:ring-ring/50',
        'data-disabled:cursor-not-allowed data-disabled:opacity-50',
        className,
      )}
      {...props}
    >
      <Radio.Indicator
        data-slot="radio-group-indicator"
        className="size-2 rounded-full bg-primary transition-transform data-starting-style:scale-0 data-ending-style:scale-0"
      />
    </Radio.Root>
  );
}

export { RadioGroup, RadioGroupItem };
export type { RadioGroupProps, RadioGroupItemProps };
