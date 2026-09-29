import type { ReactNode } from 'react';
import { Combobox as ComboboxPrimitive } from '@base-ui/react/combobox';
import { CheckIcon, ChevronDownIcon, XIcon } from 'lucide-react';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';
import { inputVariants } from '../Input';
import { Tooltip, TooltipContent, TooltipTrigger } from '../Tooltip';

/**
 * A field to type into that offers a list to pick from, shaped like an
 * `Input`. With `filter={null}` and the matches as `items` it fronts a search
 * the server does; `itemToStringLabel` is what the field shows once an item is
 * chosen. With `multiple`, `ComboboxChips` takes the place of `ComboboxInput`
 * and shows each chosen item as a chip beside the field.
 */
const Combobox = ComboboxPrimitive.Root;

type ComboboxInputProps = Omit<ComboboxPrimitive.Input.Props, 'size' | 'disabled'> & {
  size?: 'sm' | 'md' | 'lg';
  isDisabled?: boolean;
};

function ComboboxInput({ className, size, isDisabled, ...props }: ComboboxInputProps) {
  return (
    <ComboboxPrimitive.InputGroup data-slot="combobox" className="relative w-full">
      <ComboboxPrimitive.Input
        data-slot="combobox-input"
        disabled={isDisabled}
        className={cn(inputVariants({ size }), 'pe-8', className)}
        {...props}
      />
      <ComboboxPrimitive.Trigger
        data-slot="combobox-trigger"
        disabled={isDisabled}
        className="absolute inset-y-0 end-0 flex w-8 cursor-pointer items-center justify-center text-accent outline-none data-disabled:cursor-not-allowed data-disabled:opacity-50"
      >
        <ChevronDownIcon className="size-4" />
      </ComboboxPrimitive.Trigger>
    </ComboboxPrimitive.InputGroup>
  );
}

type ComboboxChipsProps = Omit<ComboboxPrimitive.InputGroup.Props, 'children' | 'render'> & {
  /** One `ComboboxChip` per chosen item. */
  children?: ReactNode;
  inputProps?: Omit<ComboboxPrimitive.Input.Props, 'size' | 'disabled'>;
  size?: 'sm' | 'md' | 'lg';
  isDisabled?: boolean;
};

function ComboboxChips({
  className,
  children,
  inputProps,
  size,
  isDisabled,
  ...props
}: ComboboxChipsProps) {
  // Rendered as the input group so the list lines up under the whole field
  // rather than under the input beside the chips.
  return (
    <ComboboxPrimitive.InputGroup
      render={<ComboboxPrimitive.Chips />}
      data-slot="combobox-chips"
      className={cn(
        inputVariants({ size }),
        'relative flex h-auto min-h-9 flex-wrap items-center gap-1 py-1 ps-1 pe-8',
        'focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/30',
        isDisabled && 'opacity-50',
        className,
      )}
      {...props}
    >
      {children}
      <ComboboxPrimitive.Input
        data-slot="combobox-input"
        disabled={isDisabled}
        {...inputProps}
        className={cn(
          'h-7 min-w-24 flex-1 bg-transparent ps-1.5 text-sm outline-none placeholder:text-muted',
          inputProps?.className,
        )}
      />
      <ComboboxPrimitive.Trigger
        data-slot="combobox-trigger"
        disabled={isDisabled}
        className="absolute inset-y-0 end-0 flex w-8 cursor-pointer items-center justify-center text-accent outline-none data-disabled:cursor-not-allowed"
      >
        <ChevronDownIcon className="size-4" />
      </ComboboxPrimitive.Trigger>
    </ComboboxPrimitive.InputGroup>
  );
}

type ComboboxChipProps = ComboboxPrimitive.Chip.Props & {
  /** Names the remove button; without it the chip cannot be removed by pointer. */
  removeLabel?: string;
};

function ComboboxChip({ className, children, removeLabel, ...props }: ComboboxChipProps) {
  return (
    <ComboboxPrimitive.Chip
      data-slot="combobox-chip"
      className={cn(
        'flex h-7 max-w-full items-center gap-1 rounded-md bg-foreground/5 ps-2 text-sm outline-none',
        removeLabel ? 'pe-0.5' : 'pe-2',
        'data-highlighted:bg-accent/15 focus-visible:ring-2 focus-visible:ring-ring/50',
        className,
      )}
      {...props}
    >
      {children}
      {removeLabel ? (
        <Tooltip>
          <TooltipTrigger
            render={
              <ComboboxPrimitive.ChipRemove
                data-slot="combobox-chip-remove"
                aria-label={removeLabel}
                className="flex size-6 cursor-pointer items-center justify-center rounded text-muted outline-none hover:bg-foreground/10 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50"
              />
            }
          >
            <XIcon className="size-3.5" />
          </TooltipTrigger>
          <TooltipContent>{m.common_remove()}</TooltipContent>
        </Tooltip>
      ) : null}
    </ComboboxPrimitive.Chip>
  );
}

type ComboboxContentProps = ComboboxPrimitive.Popup.Props &
  Pick<ComboboxPrimitive.Positioner.Props, 'side' | 'align' | 'sideOffset'>;

function ComboboxContent({
  className,
  side,
  align = 'start',
  sideOffset = 4,
  ...props
}: ComboboxContentProps) {
  return (
    <ComboboxPrimitive.Portal>
      <ComboboxPrimitive.Positioner
        data-slot="combobox-positioner"
        className="z-50 outline-none"
        side={side}
        align={align}
        sideOffset={sideOffset}
      >
        <ComboboxPrimitive.Popup
          data-slot="combobox-content"
          className={cn(
            'max-h-[min(var(--available-height),16rem)] w-(--anchor-width) origin-(--transform-origin) overflow-y-auto rounded-lg border border-border bg-popover p-1 text-sm text-foreground shadow-lg outline-none',
            'transition-[opacity,scale] duration-100 ease-out data-starting-style:scale-95 data-starting-style:opacity-0 data-ending-style:scale-95 data-ending-style:opacity-0',
            className,
          )}
          {...props}
        />
      </ComboboxPrimitive.Positioner>
    </ComboboxPrimitive.Portal>
  );
}

function ComboboxList({ className, ...props }: ComboboxPrimitive.List.Props) {
  return (
    <ComboboxPrimitive.List
      data-slot="combobox-list"
      className={cn('outline-none empty:hidden', className)}
      {...props}
    />
  );
}

function ComboboxItem({ className, children, ...props }: ComboboxPrimitive.Item.Props) {
  return (
    <ComboboxPrimitive.Item
      data-slot="combobox-item"
      className={cn(
        'grid cursor-pointer grid-cols-[1rem_1fr] items-center gap-2 rounded-md px-2 py-1.5 text-sm outline-0 select-none',
        'data-highlighted:bg-foreground/5 data-disabled:pointer-events-none data-disabled:opacity-50',
        className,
      )}
      {...props}
    >
      <ComboboxPrimitive.ItemIndicator className="col-start-1 text-accent">
        <CheckIcon className="size-4" />
      </ComboboxPrimitive.ItemIndicator>
      <div className="col-start-2 flex min-w-0 items-center justify-between gap-2">{children}</div>
    </ComboboxPrimitive.Item>
  );
}

/** Shown in place of the list when nothing matches, or while a search runs. */
function ComboboxEmpty({ className, ...props }: ComboboxPrimitive.Empty.Props) {
  return (
    <ComboboxPrimitive.Empty
      data-slot="combobox-empty"
      className={cn('px-2 py-1.5 text-sm text-muted empty:hidden', className)}
      {...props}
    />
  );
}

export {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
};
export type { ComboboxChipProps, ComboboxChipsProps, ComboboxContentProps, ComboboxInputProps };
