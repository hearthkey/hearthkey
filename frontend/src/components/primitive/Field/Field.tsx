import * as React from 'react';
import { cn } from '@/lib/cn';
import { Label } from '../Label';

/** A labelled control with optional description and error, stacked. */
function Field({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      role="group"
      data-slot="field"
      className={cn('flex w-full flex-col gap-1.5', className)}
      {...props}
    />
  );
}

/** Several fields with consistent spacing. */
function FieldGroup({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="field-group"
      className={cn('flex w-full flex-col gap-5', className)}
      {...props}
    />
  );
}

function FieldLabel({
  className,
  hint,
  children,
  ...props
}: React.ComponentProps<typeof Label> & { hint?: React.ReactNode }) {
  return (
    <Label data-slot="field-label" className={cn('w-fit', className)} {...props}>
      {children}
      {hint ? <span className="font-normal text-accent">{hint}</span> : null}
    </Label>
  );
}

function FieldDescription({ className, ...props }: React.ComponentProps<'p'>) {
  return (
    <p
      data-slot="field-description"
      className={cn('text-xs leading-snug text-accent', className)}
      {...props}
    />
  );
}

/** Renders nothing without content, so it can sit in a form unconditionally. */
function FieldError({ className, children, ...props }: React.ComponentProps<'p'>) {
  if (!children) return null;
  return (
    <p
      role="alert"
      data-slot="field-error"
      className={cn('text-sm leading-snug text-danger', className)}
      {...props}
    >
      {children}
    </p>
  );
}

/** A quiet confirmation that something happened. */
function FieldNotice({ className, children, ...props }: React.ComponentProps<'p'>) {
  if (!children) return null;
  return (
    <p
      role="status"
      data-slot="field-notice"
      className={cn('text-sm leading-snug text-success', className)}
      {...props}
    >
      {children}
    </p>
  );
}

export { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldNotice };
