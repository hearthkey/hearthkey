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
};

/**
 * One colour from a fixed set, as a row of swatches. It is a radio group, so
 * it is one tab stop and the arrow keys move the choice; each swatch is named
 * for a screen reader and in a tooltip, and the chosen one carries a check
 * and a ring, never its fill alone. Label it with `aria-labelledby`.
 */
function ColorPicker<Value extends string>({
  options,
  className,
  ...props
}: ColorPickerProps<Value>) {
  return (
    <RadioGroupPrimitive
      data-slot="color-picker"
      className={cn('flex flex-wrap gap-2', className)}
      {...props}
    >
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
    </RadioGroupPrimitive>
  );
}

export { ColorPicker };
export type { ColorOption, ColorPickerProps };
