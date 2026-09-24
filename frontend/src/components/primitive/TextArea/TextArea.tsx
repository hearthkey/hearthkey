import * as React from 'react';
import { cva } from 'class-variance-authority';
import type { VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/cn';

const textAreaVariants = cva(
  cn(
    'flex min-h-16 w-full rounded-md border border-border bg-container px-2.5 py-2 text-sm text-foreground',
    'placeholder:text-muted disabled:cursor-not-allowed disabled:opacity-50',
    'outline-none transition-[color,box-shadow] focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/30',
    'aria-invalid:border-danger aria-invalid:ring-danger/30',
  ),
  {
    variants: { isMono: { true: 'font-mono text-[14px]' } },
  },
);

type TextAreaProps = React.ComponentProps<'textarea'> &
  VariantProps<typeof textAreaVariants> & { isError?: boolean };

function TextArea({ className, isMono, isError, ...props }: TextAreaProps) {
  return (
    <textarea
      data-slot="textarea"
      aria-invalid={isError || undefined}
      className={cn(textAreaVariants({ isMono }), className)}
      {...props}
    />
  );
}

export { TextArea, textAreaVariants };
export type { TextAreaProps };
