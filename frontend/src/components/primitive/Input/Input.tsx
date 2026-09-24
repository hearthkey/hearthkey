import * as React from 'react';
import { cva } from 'class-variance-authority';
import type { VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/cn';

const inputVariants = cva(
  cn(
    'h-9 w-full min-w-0 rounded-md border border-border bg-container px-2.5 text-sm text-foreground',
    'placeholder:text-muted disabled:bg-foreground/5 disabled:opacity-50',
    'outline-none transition-[color,box-shadow] focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/30',
    'aria-invalid:border-danger aria-invalid:ring-danger/30',
  ),
  {
    variants: {
      size: { sm: 'h-8 text-sm', md: 'h-9 text-sm', lg: 'h-10 text-[15px]' },
      isMono: { true: 'font-mono text-[14px]' },
    },
    defaultVariants: { size: 'md' },
  },
);

type InputProps = Omit<React.ComponentProps<'input'>, 'size'> &
  VariantProps<typeof inputVariants> & { isError?: boolean };

function Input({ className, size, isMono, isError, ...props }: InputProps) {
  return (
    <input
      data-slot="input"
      aria-invalid={isError || undefined}
      className={cn(inputVariants({ size, isMono }), className)}
      {...props}
    />
  );
}

export { Input, inputVariants };
export type { InputProps };
