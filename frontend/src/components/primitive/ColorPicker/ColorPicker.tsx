import * as React from 'react';
import { Radio } from '@base-ui/react/radio';
import { RadioGroup as RadioGroupPrimitive } from '@base-ui/react/radio-group';
import { CheckIcon } from 'lucide-react';
import { cn } from '@/lib/cn';
import { Tooltip, TooltipContent, TooltipTrigger } from '../Tooltip';

type ColorOption<Value extends string> = {
  value: Value;
  /** The colour's name: the swatch's accessible name and its tooltip. */
  label: string;
  /** The swatch's fill, a `bg-` utility on a colour token. */
  swatch: string;
};

type ColorPickerProps<Value extends string> = Omit<RadioGroupPrimitive.Props<Value>, 'children'> & {
  options: ColorOption<Value>[];
  /** The group's label, drawn inside the group above the swatches. */
  label?: React.ReactNode;
};

/**
 * One colour from a fixed set, as a row of swatches. It is a radio group, so
 * it is one tab stop and the arrow keys move the choice; each swatch is named
 * for a screen reader and in a tooltip, and the chosen one carries a check
 * and a ring, never its fill alone. Pass the label as `label` and point
 * `aria-labelledby` at it, so the name sits inside the group it names.
 */
function ColorPicker<Value extends string>({
  options,
  label,
  className,
  ...props
}: ColorPickerProps<Value>) {
  return (
    <RadioGroupPrimitive
      data-slot="color-picker"
      className={cn('flex flex-col gap-1.5', className)}
      {...props}
    >
      {label}
      <div data-slot="color-picker-swatches" className="flex flex-wrap gap-2">
        {options.map((option) => (
          <Tooltip key={option.value}>
            <TooltipTrigger
              render={
                <Radio.Root
                  value={option.value}
                  aria-label={option.label}
                  data-slot="color-picker-swatch"
                  className={cn(
                    'flex size-7 cursor-pointer items-center justify-center rounded-md outline-none',
                    'ring-offset-2 ring-offset-container data-checked:ring-2 data-checked:ring-foreground',
                    'focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring',
                    'data-disabled:cursor-not-allowed data-disabled:opacity-50',
                    option.swatch,
                  )}
                >
                  <Radio.Indicator
                    data-slot="color-picker-indicator"
                    className="text-primary-foreground transition-transform data-starting-style:scale-0 data-ending-style:scale-0"
                  >
                    <CheckIcon className="size-4" strokeWidth={3} />
                  </Radio.Indicator>
                </Radio.Root>
              }
            />
            <TooltipContent>{option.label}</TooltipContent>
          </Tooltip>
        ))}
      </div>
    </RadioGroupPrimitive>
  );
}

export { ColorPicker };
export type { ColorOption, ColorPickerProps };
