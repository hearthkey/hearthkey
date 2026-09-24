import * as React from 'react';
import { AlertDialog as AlertDialogPrimitive } from '@base-ui/react/alert-dialog';
import { cn } from '@/lib/cn';
import { Button } from '../Button';
import {
  DIALOG_CONTENT_WIDTH_CLASSNAME,
  DIALOG_OVERLAY_CLASSNAME,
  DIALOG_POPUP_CLASSNAME,
} from '../Dialog';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { Field, FieldLabel } from '../Field';
import { Input } from '../Input';

type ConfirmationContextValue = {
  confirmationValue?: string;
  inputValue: string;
  isConfirmed: boolean;
  setInputValue: React.Dispatch<React.SetStateAction<string>>;
};

const ConfirmationContext = React.createContext<ConfirmationContextValue>({
  inputValue: '',
  isConfirmed: true,
  setInputValue: () => undefined,
});

type AlertDialogProps = AlertDialogPrimitive.Root.Props & {
  /** When set, the action stays disabled until this exact text is typed. */
  confirmationValue?: string;
};

/**
 * A question that interrupts: clicking outside does not dismiss it, the person
 * has to choose (Escape counts as Cancel). Optionally demands a typed
 * confirmation first.
 */
function AlertDialog({ confirmationValue, onOpenChange, ...props }: AlertDialogProps) {
  const [inputValue, setInputValue] = React.useState('');
  const isConfirmed = confirmationValue === undefined || inputValue === confirmationValue;
  const value = React.useMemo(
    () => ({ confirmationValue, inputValue, isConfirmed, setInputValue }),
    [confirmationValue, inputValue, isConfirmed],
  );
  return (
    <ConfirmationContext.Provider value={value}>
      <AlertDialogPrimitive.Root
        onOpenChange={(open, details) => {
          if (!open) setInputValue('');
          onOpenChange?.(open, details);
        }}
        {...props}
      />
    </ConfirmationContext.Provider>
  );
}

function AlertDialogTrigger(props: AlertDialogPrimitive.Trigger.Props) {
  return <AlertDialogPrimitive.Trigger data-slot="alert-dialog-trigger" {...props} />;
}

function AlertDialogOverlay({ className, ...props }: AlertDialogPrimitive.Backdrop.Props) {
  return (
    <AlertDialogPrimitive.Backdrop
      data-slot="alert-dialog-overlay"
      className={cn(DIALOG_OVERLAY_CLASSNAME, className)}
      {...props}
    />
  );
}

function AlertDialogContent({ className, ...props }: AlertDialogPrimitive.Popup.Props) {
  return (
    <AlertDialogPrimitive.Portal>
      <AlertDialogOverlay />
      <AlertDialogPrimitive.Popup
        data-slot="alert-dialog-content"
        className={cn(
          'fixed top-1/2 left-1/2 z-50 flex -translate-x-1/2 -translate-y-1/2 flex-col gap-5 rounded-xl border border-border bg-popover p-6 text-foreground shadow-xl outline-none',
          DIALOG_POPUP_CLASSNAME,
          DIALOG_CONTENT_WIDTH_CLASSNAME,
          className,
        )}
        {...props}
      />
    </AlertDialogPrimitive.Portal>
  );
}

function AlertDialogHeader({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="alert-dialog-header"
      className={cn('flex flex-col gap-1.5 text-start', className)}
      {...props}
    />
  );
}

function AlertDialogFooter({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="alert-dialog-footer"
      className={cn('flex flex-row flex-wrap justify-end gap-2', className)}
      {...props}
    />
  );
}

function AlertDialogTitle({ className, ...props }: AlertDialogPrimitive.Title.Props) {
  return (
    <AlertDialogPrimitive.Title
      data-slot="alert-dialog-title"
      className={cn('text-lg leading-tight font-semibold tracking-tight break-words', className)}
      {...props}
    />
  );
}

function AlertDialogDescription({ className, ...props }: AlertDialogPrimitive.Description.Props) {
  return (
    <AlertDialogPrimitive.Description
      data-slot="alert-dialog-description"
      className={cn('text-[15px] leading-relaxed text-accent', className)}
      {...props}
    />
  );
}

/** The typed-confirmation input; reads the value the AlertDialog was given. */
function AlertDialogConfirmationField({ className, ...props }: React.ComponentProps<'div'>) {
  const id = React.useId();
  const { confirmationValue, inputValue, setInputValue } = React.useContext(ConfirmationContext);
  if (confirmationValue === undefined) return null;
  return (
    <div data-slot="alert-dialog-confirmation-field" className={cn(className)} {...props}>
      <Field>
        <FieldLabel htmlFor={id} className="font-normal text-accent">
          <span>
            <Rich
              text={m.common_type_to_confirm({ value: confirmationValue })}
              tags={{ value: (s) => <span className="font-medium text-foreground">{s}</span> }}
            />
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
  );
}

type AlertDialogButtonProps = Omit<AlertDialogPrimitive.Close.Props, 'render' | 'disabled'> &
  Pick<React.ComponentProps<typeof Button>, 'variant' | 'size' | 'isDisabled' | 'isPending'>;

/**
 * The committing button. Closes the dialog on click unless the handler calls
 * `preventDefault()`, for callers that close it themselves once work is done.
 */
function AlertDialogAction({
  variant = 'danger',
  size = 'md',
  isDisabled = false,
  isPending = false,
  onClick,
  ...props
}: AlertDialogButtonProps) {
  const { isConfirmed } = React.useContext(ConfirmationContext);
  const disabled = isDisabled || isPending || !isConfirmed;
  return (
    <AlertDialogPrimitive.Close
      data-slot="alert-dialog-action"
      disabled={disabled}
      onClick={(e) => {
        onClick?.(e);
        if (e.defaultPrevented) e.preventBaseUIHandler();
      }}
      render={<Button variant={variant} size={size} isPending={isPending} isDisabled={disabled} />}
      {...props}
    />
  );
}

function AlertDialogCancel({
  variant = 'ghost',
  size = 'md',
  isDisabled = false,
  ...props
}: Omit<AlertDialogButtonProps, 'isPending'>) {
  return (
    <AlertDialogPrimitive.Close
      data-slot="alert-dialog-cancel"
      disabled={isDisabled}
      render={<Button variant={variant} size={size} isDisabled={isDisabled} />}
      {...props}
    />
  );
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
};
