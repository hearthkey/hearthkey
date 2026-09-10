import * as React from 'react'
import * as SheetPrimitive from '@radix-ui/react-dialog'
import { XIcon } from 'lucide-react'
import { cn } from '@/lib/cn'
import { IconButton } from '../IconButton'

function Sheet(props: React.ComponentProps<typeof SheetPrimitive.Root>) {
  return <SheetPrimitive.Root data-slot="sheet" {...props} />
}

function SheetTrigger(props: React.ComponentProps<typeof SheetPrimitive.Trigger>) {
  return <SheetPrimitive.Trigger data-slot="sheet-trigger" {...props} />
}

function SheetClose(props: React.ComponentProps<typeof SheetPrimitive.Close>) {
  return <SheetPrimitive.Close data-slot="sheet-close" {...props} />
}

function SheetOverlay({
  className,
  ...props
}: React.ComponentProps<typeof SheetPrimitive.Overlay>) {
  return (
    <SheetPrimitive.Overlay
      data-slot="sheet-overlay"
      className={cn(
        'fixed inset-0 z-50 bg-black/30 data-[state=closed]:animate-out data-[state=closed]:duration-200 data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:duration-200 data-[state=open]:fade-in-0',
        className,
      )}
      {...props}
    />
  )
}

/**
 * A panel from an edge, for editing beside the page. `isDismissable={false}`
 * removes the close button and ignores Escape and outside clicks, for content
 * that must be acknowledged with its own button (a secret shown once).
 */
function SheetContent({
  className,
  children,
  side = 'right',
  isDismissable = true,
  onEscapeKeyDown,
  onInteractOutside,
  ...props
}: React.ComponentProps<typeof SheetPrimitive.Content> & {
  side?: 'top' | 'right' | 'bottom' | 'left'
  isDismissable?: boolean
}) {
  return (
    <SheetPrimitive.Portal>
      <SheetOverlay />
      <SheetPrimitive.Content
        data-slot="sheet-content"
        onEscapeKeyDown={(e) => {
          if (!isDismissable) e.preventDefault()
          onEscapeKeyDown?.(e)
        }}
        onInteractOutside={(e) => {
          if (!isDismissable) e.preventDefault()
          onInteractOutside?.(e)
        }}
        className={cn(
          'fixed z-50 flex flex-col bg-popover text-foreground shadow-2xl outline-none data-[state=closed]:animate-out data-[state=closed]:duration-200 data-[state=open]:animate-in data-[state=open]:duration-200',
          side === 'right' &&
            'inset-y-0 right-0 h-full w-full border-l border-border data-[state=closed]:slide-out-to-right-8 data-[state=open]:slide-in-from-right-8 sm:max-w-lg',
          side === 'left' &&
            'inset-y-0 left-0 h-full w-full border-r border-border data-[state=closed]:slide-out-to-left-8 data-[state=open]:slide-in-from-left-8 sm:max-w-lg',
          side === 'top' &&
            'inset-x-0 top-0 h-auto border-b border-border data-[state=closed]:slide-out-to-top-8 data-[state=open]:slide-in-from-top-8',
          side === 'bottom' &&
            'inset-x-0 bottom-0 h-auto border-t border-border data-[state=closed]:slide-out-to-bottom-8 data-[state=open]:slide-in-from-bottom-8',
          className,
        )}
        {...props}
      >
        {children}
        {isDismissable ? (
          <SheetPrimitive.Close asChild>
            <IconButton
              variant="ghost-muted"
              size="xs"
              aria-label="Close"
              className="absolute top-4 right-4"
            >
              <XIcon />
            </IconButton>
          </SheetPrimitive.Close>
        ) : null}
      </SheetPrimitive.Content>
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

function SheetTitle({ className, ...props }: React.ComponentProps<typeof SheetPrimitive.Title>) {
  return (
    <SheetPrimitive.Title
      data-slot="sheet-title"
      className={cn('text-lg leading-tight font-semibold tracking-tight break-all', className)}
      {...props}
    />
  )
}

function SheetDescription({
  className,
  ...props
}: React.ComponentProps<typeof SheetPrimitive.Description>) {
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
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
}
