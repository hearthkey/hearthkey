import * as React from 'react';
import { cn } from '@/lib/cn';

function Table({
  className,
  containerClassName,
  ...props
}: React.ComponentProps<'table'> & { containerClassName?: string }) {
  return (
    <div
      data-slot="table-container"
      className={cn(
        'relative w-full overflow-x-auto rounded-lg border border-border bg-container',
        containerClassName,
      )}
    >
      <table
        data-slot="table"
        className={cn('w-full caption-bottom text-[15px]', className)}
        {...props}
      />
    </div>
  );
}

function TableHeader({ className, ...props }: React.ComponentProps<'thead'>) {
  return (
    <thead
      data-slot="table-header"
      className={cn('[&_tr]:hover:bg-transparent', className)}
      {...props}
    />
  );
}

function TableBody({ className, ...props }: React.ComponentProps<'tbody'>) {
  return (
    <tbody
      data-slot="table-body"
      className={cn('[&>tr:last-of-type]:border-b-0 [&>tr:last-of-type>td]:border-b-0', className)}
      {...props}
    />
  );
}

function TableRow({ className, ...props }: React.ComponentProps<'tr'>) {
  return (
    <tr
      data-slot="table-row"
      className={cn(
        'border-b border-border transition-colors duration-75 hover:bg-container-hover data-[state=selected]:bg-container-hover',
        props.onClick && 'cursor-pointer',
        className,
      )}
      {...props}
    />
  );
}

type TableColumnVariant = 'default' | 'action' | 'numeric';

type TableColumnSize = 'default' | 'min';

function TableHead({
  className,
  variant = 'default',
  size = 'default',
  ...props
}: React.ComponentProps<'th'> & { variant?: TableColumnVariant; size?: TableColumnSize }) {
  return (
    <th
      data-slot="table-head"
      data-variant={variant}
      data-size={size}
      className={cn(
        'h-9 border-b border-border px-4 text-start align-middle text-xs font-medium tracking-wide whitespace-nowrap text-accent select-none',
        variant === 'action' && 'text-end',
        variant === 'numeric' && 'text-end',
        (size === 'min' || variant == 'action') && 'w-0',
        className,
      )}
      {...props}
    />
  );
}

function TableCell({
  className,
  variant = 'default',
  isTruncatable,
  ...props
}: React.ComponentProps<'td'> & { variant?: TableColumnVariant; isTruncatable?: boolean }) {
  return (
    <td
      data-slot="table-cell"
      data-variant={variant}
      className={cn(
        'border-b border-border px-4 py-2.5 align-middle text-foreground',
        isTruncatable && 'max-w-0 truncate',
        variant === 'action' && 'text-end whitespace-nowrap',
        variant === 'numeric' && 'text-end tabular-nums',
        className,
      )}
      {...props}
    />
  );
}

/** A single full-width row for "nothing here" and errors. */
function TableEmpty({ className, colSpan, ...props }: React.ComponentProps<'td'>) {
  return (
    <tr data-slot="table-empty">
      <td
        colSpan={colSpan}
        className={cn('px-4 py-6 text-[15px] text-accent', className)}
        {...props}
      />
    </tr>
  );
}

function TableCaption({ className, ...props }: React.ComponentProps<'caption'>) {
  return (
    <caption
      data-slot="table-caption"
      className={cn('border-t border-border px-4 py-2 text-start text-xs text-muted', className)}
      {...props}
    />
  );
}

export { Table, TableBody, TableCaption, TableCell, TableEmpty, TableHead, TableHeader, TableRow };
export type { TableColumnSize, TableColumnVariant };
