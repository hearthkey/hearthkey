import * as React from 'react'
import { Dialog as SheetPrimitive } from '@base-ui/react/dialog'
import { XIcon } from 'lucide-react'
import { cn } from '@/lib/cn'
import { IconButton } from '../IconButton'

const DismissableContext = React.createContext(true)

type SheetProps = SheetPrimitive.Root.Props & {
  /**
   * `false` removes the close button and ignores Escape and outside clicks,
   * for content that must be acknowledged with its own button (a secret shown once).
   */
  isDismissable?: boolean
}

/** A panel from an edge, for editing beside the page. */
function Sheet({ isDismissable = true, onOpenChange, ...props }: SheetProps) {
  return (
    <DismissableContext.Provider value={isDismissable}>
      <SheetPrimitive.Root
        disablePointerDismissal={!isDismissable}
        onOpenChange={(open, details) => {
          if (!open && !isDismissable && details.reason === 'escape-key') {
            details.cancel()
            return
          }
          onOpenChange?.(open, details)
        }}
        {...props}
      />
    </DismissableContext.Provider>
  )
}

function SheetTrigger(props: SheetPrimitive.Trigger.Props) {
  return <SheetPrimitive.Trigger data-slot="sheet-trigger" {...props} />
}

function SheetClose(props: SheetPrimitive.Close.Props) {
  return <SheetPrimitive.Close data-slot="sheet-close" {...props} />
}

function SheetOverlay({ className, ...props }: SheetPrimitive.Backdrop.Props) {
  return (
    <SheetPrimitive.Backdrop
      data-slot="sheet-overlay"
      className={cn(
        'fixed inset-0 z-50 min-h-dvh bg-black/30 transition-opacity duration-200 ease-out data-starting-style:opacity-0 data-ending-style:opacity-0 supports-[-webkit-touch-callout:none]:absolute',
        className,
      )}
      {...props}
    />
  )
}

type SheetContentProps = Omit<SheetPrimitive.Popup.Props, 'initialFocus'> & {
  side?: 'top' | 'right' | 'bottom' | 'left'
  /** Where focus lands on open; `'panel'` keeps it on the panel itself rather than its first field. */
  initialFocus?: SheetPrimitive.Popup.Props['initialFocus'] | 'panel'
}

function SheetContent({
  className,
  children,
  side = 'right',
  initialFocus,
  ...props
}: SheetContentProps) {
  const isDismissable = React.useContext(DismissableContext)
  const panelRef = React.useRef<HTMLDivElement>(null)
  return (
    <SheetPrimitive.Portal>
      <SheetOverlay />
      <SheetPrimitive.Popup
        ref={panelRef}
        data-slot="sheet-content"
        initialFocus={initialFocus === 'panel' ? panelRef : initialFocus}
        className={cn(
          'fixed z-50 flex flex-col bg-popover text-foreground shadow-2xl outline-none transition-[translate,opacity] duration-200 ease-out data-starting-style:opacity-0 data-ending-style:opacity-0',
          side === 'right' &&
            'inset-y-0 right-0 h-full w-full border-l border-border data-starting-style:translate-x-8 data-ending-style:translate-x-8 sm:max-w-lg',
          side === 'left' &&
            'inset-y-0 left-0 h-full w-full border-r border-border data-starting-style:-translate-x-8 data-ending-style:-translate-x-8 sm:max-w-lg',
          side === 'top' &&
            'inset-x-0 top-0 h-auto border-b border-border data-starting-style:-translate-y-8 data-ending-style:-translate-y-8',
          side === 'bottom' &&
            'inset-x-0 bottom-0 h-auto border-t border-border data-starting-style:translate-y-8 data-ending-style:translate-y-8',
          className,
        )}
        {...props}
      >
        {children}
        {isDismissable ? (
          <SheetPrimitive.Close
            render={
              <IconButton
                variant="ghost-muted"
                size="xs"
                aria-label="Close"
                className="absolute top-4 right-4"
              />
            }
          >
            <XIcon />
          </SheetPrimitive.Close>
        ) : null}
      </SheetPrimitive.Popup>
    </SheetPrimitive.Portal>
  )
}

function SheetHeader({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="sheet-header"
      className={cn('flex flex-col gap-1.5 px-6 pt-5 pr-14 pb-4', className)}
      {...props}
    />
  )
}

function SheetBody({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="sheet-body"
      className={cn('min-h-0 flex-1 overflow-y-auto px-6 pb-6', className)}
      {...props}
    />
  )
}

function SheetFooter({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="sheet-footer"
      className={cn('mt-auto flex gap-2 border-t border-border px-6 py-4', className)}
      {...props}
    />
  )
}

function SheetTitle({ className, ...props }: SheetPrimitive.Title.Props) {
  return (
    <SheetPrimitive.Title
      data-slot="sheet-title"
      className={cn('text-lg leading-tight font-semibold tracking-tight break-all', className)}
      {...props}
    />
  )
}

function SheetDescription({ className, ...props }: SheetPrimitive.Description.Props) {
  return (
    <SheetPrimitive.Description
      data-slot="sheet-description"
      className={cn('text-[15px] leading-relaxed text-accent', className)}
      {...props}
    />
  )
}

export {
  Sheet,
  SheetBody,
  SheetClose,
  SheetContent,
  type SheetContentProps,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  type SheetProps,
  SheetTitle,
  SheetTrigger,
}
