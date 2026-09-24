import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';

/** One thing a story shows, with a short label above and a note beside it. */
export function Example({
  label,
  note,
  className,
  children,
}: {
  label: string;
  note?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <section data-slot="example" className="space-y-2">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h2 className="text-sm font-medium">{label}</h2>
        {note ? <p className="text-xs text-accent">{note}</p> : null}
      </div>
      <div className={cn('rounded-lg border border-border bg-container p-4', className)}>
        {children}
      </div>
    </section>
  );
}

/** Items side by side, wrapping. */
export function Row({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn('flex flex-wrap items-center gap-3', className)}>{children}</div>;
}

/** Items stacked. */
export function Stack({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn('flex flex-col gap-3', className)}>{children}</div>;
}
