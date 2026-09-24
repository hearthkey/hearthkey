import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';

export interface AccountCardProps {
  /** The in-page anchor the sidebar on `/account` links to. */
  id: string;
  title: ReactNode;
  /** Shown after the title, for instance a two-step or instance-role badge. */
  badge?: ReactNode;
  /** A control that belongs to the whole section, at the top right (for
   * instance "Sign out everywhere else"), never a per-row action. */
  actions?: ReactNode;
  /** False for a card whose content is a table with its own header row and
   * no outer padding (Sessions, Your access); true (the default) pads the
   * body for a card of fields (Profile, Sign-in, Preferences). */
  padded?: boolean;
  children: ReactNode;
}

/**
 * One section of the account page (M5.2): a titled card that saves itself,
 * with no page-level save. Every section on `/account` is one of these.
 */
export function AccountCard({
  id,
  title,
  badge,
  actions,
  padded = true,
  children,
}: AccountCardProps) {
  return (
    <section
      id={id}
      data-slot="account-card"
      className="scroll-mt-4 space-y-0 rounded-lg border border-border bg-container"
    >
      <div
        className={cn(
          'flex flex-wrap items-center gap-2',
          padded ? 'px-5 pt-5' : 'border-b border-border px-4 py-3',
        )}
      >
        <h2 className="text-base font-semibold tracking-tight text-foreground">{title}</h2>
        {badge}
        {actions ? <div className="ms-auto flex items-center gap-2">{actions}</div> : null}
      </div>
      <div className={padded ? 'space-y-5 p-5 pt-4' : ''}>{children}</div>
    </section>
  );
}
