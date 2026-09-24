import { Slider as SliderPrimitive } from '@base-ui/react/slider';
import { cn } from '@/lib/cn';

type SliderProps = Omit<SliderPrimitive.Root.Props<number>, 'children'> & {
  /**
   * What the thumb is called. A slider is usually set beside its two extremes
   * rather than under a written label, so the name is given here and lands on
   * the range input a keyboard and a screen reader actually reach.
   */
  label: string;
};

/**
 * One value dragged along a track, for a setting that has no meaningful
 * numbers to type: the photo cropper's zoom. Arrow keys step by `step`, Page
 * Up and Page Down by `largeStep`, Home and End go to the ends.
 */
function Slider({ label, className, ...props }: SliderProps) {
  return (
    <SliderPrimitive.Root data-slot="slider" className={cn('w-full', className)} {...props}>
      <SliderPrimitive.Control
        data-slot="slider-control"
        className="flex h-5 w-full touch-none items-center select-none"
      >
        <SliderPrimitive.Track
          data-slot="slider-track"
          className="h-1.5 w-full rounded-full bg-foreground/15 select-none"
        >
          <SliderPrimitive.Indicator
            data-slot="slider-indicator"
            className="rounded-full bg-primary select-none"
          />
          <SliderPrimitive.Thumb
            data-slot="slider-thumb"
            getAriaLabel={() => label}
            className={cn(
              'size-4 cursor-grab rounded-full border border-primary bg-background shadow select-none',
              'outline-0 focus-visible:ring-2 focus-visible:ring-ring/50',
              'data-dragging:cursor-grabbing data-disabled:cursor-default data-disabled:opacity-50',
            )}
          />
        </SliderPrimitive.Track>
      </SliderPrimitive.Control>
    </SliderPrimitive.Root>
  );
}

export { Slider };
export type { SliderProps };
