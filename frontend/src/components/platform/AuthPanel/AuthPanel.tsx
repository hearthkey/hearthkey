import * as React from 'react';
import { cn } from '@/lib/cn';

type AuthPanelProps = React.ComponentProps<'section'> & { title: string; intro?: React.ReactNode };

/** Layout for the focused screens: sign in, setup, CLI authorization. */
function AuthPanel({ title, intro, className, children, ...props }: AuthPanelProps) {
  return (
    <section
      data-slot="auth-panel"
      className={cn('mx-auto w-full max-w-sm pt-[8vh]', className)}
      {...props}
    >
      <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
      {intro ? (
        <div className="mt-2 space-y-2 text-[15px] leading-relaxed text-accent">{intro}</div>
      ) : null}
      {children ? <div className="mt-8">{children}</div> : null}
    </section>
  );
}

export { AuthPanel };
export type { AuthPanelProps };
