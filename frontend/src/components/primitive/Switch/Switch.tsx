import { Switch as SwitchPrimitive } from '@base-ui/react/switch';
import { cn } from '@/lib/cn';

type SwitchProps = SwitchPrimitive.Root.Props;

/** An on/off control for a setting that takes effect immediately, no form to submit. */
function Switch({ className, ...props }: SwitchProps) {
  return (
    <SwitchPrimitive.Root
      data-slot="switch"
      className={cn(
        'inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border border-border bg-foreground/15 outline-0 transition-colors',
        'focus-visible:ring-2 focus-visible:ring-ring/50',
        'data-checked:border-primary data-checked:bg-primary',
        'disabled:pointer-events-none disabled:opacity-50',
        className,
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb
        data-slot="switch-thumb"
        className={cn(
          'pointer-events-none block size-3.5 translate-x-0.5 rtl:-translate-x-0.5 rounded-full bg-background shadow transition-transform',
          'data-checked:translate-x-[18px] rtl:data-checked:-translate-x-[18px]',
        )}
      />
    </SwitchPrimitive.Root>
  );
}

export { Switch };
export type { SwitchProps };
