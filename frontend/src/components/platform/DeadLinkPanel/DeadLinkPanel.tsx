import type { ReactNode } from 'react';
import { AuthPanel } from '../AuthPanel';
import { m } from '@/paraglide/messages';

/**
 * The one message an invitation or password-reset link shows once it stops
 * working: never which of the three reasons (used, replaced or expired), and
 * never whether the account exists (D04, M7.2). The caller supplies the
 * action, usually a link back to sign in, so this component carries no
 * router dependency of its own.
 */
function DeadLinkPanel({ children }: { children?: ReactNode }) {
  return (
    <AuthPanel
      title={m.dead_link_title()}
      intro={
        <>
          <p>{m.dead_link_reason()}</p>
          <p>{m.dead_link_help()}</p>
        </>
      }
    >
      {children}
    </AuthPanel>
  );
}

export { DeadLinkPanel };
