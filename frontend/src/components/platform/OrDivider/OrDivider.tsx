import type * as React from 'react';
import { cn } from '@/lib/cn';

interface OrDividerProps extends Omit<React.ComponentProps<'div'>, 'children'> {
  /** The word in the middle: "or" above a password, "another way" above the
   * second step's other methods. Always a message, never a literal. */
  label: string;
}

/**
 * A rule with a word in the middle, between one way of proving who you are
 * and another (M6.3, M7.1). The step-up dialog and the sign-in page draw the
 * same one, so it lives here rather than in either of them.
 */
function OrDivider({ label, className, ...props }: OrDividerProps) {
  return (
    <div
      data-slot="or-divider"
      className={cn('flex items-center gap-3 text-xs text-accent', className)}
      {...props}
    >
      <span className="h-px flex-1 bg-border" />
      {label}
      <span className="h-px flex-1 bg-border" />
    </div>
  );
}

export { OrDivider };
export type { OrDividerProps };
