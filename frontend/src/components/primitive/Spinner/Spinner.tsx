import { cva } from 'class-variance-authority';
import type { VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

const spinnerVariants = cva(
  'inline-block animate-spin rounded-full border-current border-t-transparent',
  {
    variants: {
      size: {
        xs: 'size-3 border-[1.5px]',
        sm: 'size-4 border-2',
        md: 'size-5 border-2',
        lg: 'size-8 border-[3px]',
      },
    },
    defaultVariants: { size: 'sm' },
  },
);

type SpinnerProps = React.ComponentProps<'span'> & VariantProps<typeof spinnerVariants>;

/** A quiet rotating ring, used inside pending buttons and as a page loader. */
function Spinner({ className, size, ...props }: SpinnerProps) {
  return (
    <span
      role="status"
      aria-label={m.common_loading()}
      data-slot="spinner"
      className={cn(spinnerVariants({ size }), className)}
      {...props}
    />
  );
}

export { Spinner, spinnerVariants };
export type { SpinnerProps };
