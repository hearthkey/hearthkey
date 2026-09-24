import * as React from 'react';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogConfirmationField,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/primitive';
import { FieldError } from '@/components/primitive';
import { describeError } from '@/lib/api';
import { m } from '@/paraglide/messages';

type ConfirmDialogProps = {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  title: React.ReactNode;
  description?: React.ReactNode;
  confirmLabel: string;
  /** Require this text to be typed before the action is enabled. */
  confirmationValue?: string;
  variant?: 'danger' | 'primary';
  isPending?: boolean;
  error?: unknown;
  onConfirm: () => void;
};

/**
 * A yes-or-no question before something that cannot be undone. The dialog
 * stays open while pending and on error, so the outcome is seen in place.
 */
function ConfirmDialog({
  isOpen,
  onOpenChange,
  title,
  description,
  confirmLabel,
  confirmationValue,
  variant = 'danger',
  isPending,
  error,
  onConfirm,
}: ConfirmDialogProps) {
  return (
    <AlertDialog
      open={isOpen}
      confirmationValue={confirmationValue}
      onOpenChange={(open) => {
        if (!open && isPending) return;
        onOpenChange(open);
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          {description ? <AlertDialogDescription>{description}</AlertDialogDescription> : null}
        </AlertDialogHeader>
        <AlertDialogConfirmationField />
        <FieldError>{error ? describeError(error) : null}</FieldError>
        <AlertDialogFooter>
          <AlertDialogCancel isDisabled={isPending}>{m.common_cancel()}</AlertDialogCancel>
          <AlertDialogAction
            variant={variant}
            isPending={isPending}
            onClick={(e) => {
              e.preventDefault(); // the caller closes the dialog once the work is done
              onConfirm();
            }}
          >
            {confirmLabel}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export { ConfirmDialog };
export type { ConfirmDialogProps };
