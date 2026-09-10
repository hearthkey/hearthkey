import * as React from 'react'
import * as AlertDialogPrimitive from '@radix-ui/react-alert-dialog'
import { cn } from '@/lib/cn'
import { Button } from '../Button'
import { DIALOG_CONTENT_WIDTH_CLASSNAME } from '../Dialog'
import { Field, FieldLabel } from '../Field'
import { Input } from '../Input'

type ConfirmationContextValue = {
  confirmationValue?: string
  inputValue: string
  isConfirmed: boolean
  setInputValue: React.Dispatch<React.SetStateAction<string>>
}

const ConfirmationContext = React.createContext<ConfirmationContextValue>({
  inputValue: '',
  isConfirmed: true,
  setInputValue: () => undefined,
})

type AlertDialogProps = React.ComponentProps<typeof AlertDialogPrimitive.Root> & {
  /** When set, the action stays disabled until this exact text is typed. */
  confirmationValue?: string
}

/**
 * A question that interrupts: Escape and the backdrop do not dismiss it, the
 * person has to choose. Optionally demands a typed confirmation first.
 */
function AlertDialog({ confirmationValue, onOpenChange, ...props }: AlertDialogProps) {
  const [inputValue, setInputValue] = React.useState('')
  const isConfirmed = confirmationValue === undefined || inputValue === confirmationValue
  const value = React.useMemo(
    () => ({ confirmationValue, inputValue, isConfirmed, setInputValue }),
    [confirmationValue, inputValue, isConfirmed],
  )
  return (
    <ConfirmationContext.Provider value={value}>
      <AlertDialogPrimitive.Root
        data-slot="alert-dialog"
        onOpenChange={(open) => {
          if (!open) setInputValue('')
          onOpenChange?.(open)
        }}
        {...props}
      />
    </ConfirmationContext.Provider>
  )
}

function AlertDialogTrigger(props: React.ComponentProps<typeof AlertDialogPrimitive.Trigger>) {
  return <AlertDialogPrimitive.Trigger data-slot="alert-dialog-trigger" {...props} />
}

function AlertDialogOverlay({
  className,
  ...props
}: React.ComponentProps<typeof AlertDialogPrimitive.Overlay>) {
  return (
    <AlertDialogPrimitive.Overlay
      data-slot="alert-dialog-overlay"
      className={cn(
        'fixed inset-0 z-50 bg-black/40 data-[state=closed]:animate-out data-[state=closed]:duration-100 data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:duration-150 data-[state=open]:fade-in-0',
        className,
      )}
      {...props}
    />
  )
}

function AlertDialogContent({
  className,
  ...props
}: React.ComponentProps<typeof AlertDialogPrimitive.Content>) {
  return (
    <AlertDialogPrimitive.Portal>
      <AlertDialogOverlay />
      <AlertDialogPrimitive.Content
        data-slot="alert-dialog-content"
        className={cn(
          'fixed top-1/2 left-1/2 z-50 flex -translate-x-1/2 -translate-y-1/2 flex-col gap-5 rounded-xl border border-border bg-popover p-6 text-foreground shadow-xl outline-none',
          'data-[state=closed]:animate-out data-[state=closed]:duration-100 data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:duration-150 data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95',
          DIALOG_CONTENT_WIDTH_CLASSNAME,
          className,
        )}
        {...props}
      />
    </AlertDialogPrimitive.Portal>
  )
}

function AlertDialogHeader({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="alert-dialog-header"
      className={cn('flex flex-col gap-1.5 text-left', className)}
      {...props}
    />
  )
}

function AlertDialogFooter({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="alert-dialog-footer"
      className={cn('flex flex-row flex-wrap justify-end gap-2', className)}
      {...props}
    />
  )
}

function AlertDialogTitle({
  className,
  ...props
}: React.ComponentProps<typeof AlertDialogPrimitive.Title>) {
  return (
    <AlertDialogPrimitive.Title
      data-slot="alert-dialog-title"
      className={cn('text-lg leading-tight font-semibold tracking-tight break-words', className)}
      {...props}
    />
  )
}

function AlertDialogDescription({
  className,
  ...props
}: React.ComponentProps<typeof AlertDialogPrimitive.Description>) {
  return (
    <AlertDialogPrimitive.Description
      data-slot="alert-dialog-description"
      className={cn('text-[15px] leading-relaxed text-accent', className)}
      {...props}
    />
  )
}

/** The typed-confirmation input; reads the value the AlertDialog was given. */
function AlertDialogConfirmationField({ className, ...props }: React.ComponentProps<'div'>) {
  const id = React.useId()
  const { confirmationValue, inputValue, setInputValue } = React.useContext(ConfirmationContext)
  if (confirmationValue === undefined) return null
  return (
    <div data-slot="alert-dialog-confirmation-field" className={cn(className)} {...props}>
      <Field>
        <FieldLabel htmlFor={id} className="font-normal text-accent">
          <span>
            Type <span className="font-medium text-foreground">{confirmationValue}</span> to
            confirm.
          </span>
        </FieldLabel>
        <Input
          id={id}
          autoComplete="off"
          autoFocus
          spellCheck={false}
          placeholder={confirmationValue}
          value={inputValue}
          onChange={(e) => setInputValue(e.target.value)}
        />
      </Field>
    </div>
  )
}

/** The committing button; closes the dialog on click unless the click is prevented. */
function AlertDialogAction({
  variant = 'danger',
  size = 'md',
  isDisabled = false,
  isPending = false,
  ...props
}: Omit<React.ComponentProps<typeof AlertDialogPrimitive.Action>, 'asChild'> &
  Pick<React.ComponentProps<typeof Button>, 'variant' | 'size' | 'isDisabled' | 'isPending'>) {
  const { isConfirmed } = React.useContext(ConfirmationContext)
  return (
    <AlertDialogPrimitive.Action asChild>
      <Button
        data-slot="alert-dialog-action"
        variant={variant}
        size={size}
        isPending={isPending}
        isDisabled={isDisabled || !isConfirmed}
        {...props}
      />
    </AlertDialogPrimitive.Action>
  )
}

function AlertDialogCancel({
  variant = 'ghost',
  size = 'md',
  isDisabled = false,
  ...props
}: React.ComponentProps<typeof AlertDialogPrimitive.Cancel> &
  Pick<React.ComponentProps<typeof Button>, 'variant' | 'size' | 'isDisabled'>) {
  return (
    <Button variant={variant} size={size} isDisabled={isDisabled} asChild>
      <AlertDialogPrimitive.Cancel data-slot="alert-dialog-cancel" {...props} />
    </Button>
  )
}

export {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogConfirmationField,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogOverlay,
  AlertDialogTitle,
  AlertDialogTrigger,
}
