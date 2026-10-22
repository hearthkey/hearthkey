import { cn } from '@/lib/cn';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

/**
 * The banner on the organization pages while organizations are turned off on
 * the instance (`features.organizations` false on `/status`): what still
 * works, and the setting that turns them on. The page decides when to show
 * it; it says the same thing to everyone it is shown to.
 */
export function OrganizationsOffNotice({ className }: { className?: string }) {
  return (
    <div
      data-slot="organizations-off-notice"
      role="status"
      className={cn(
        'space-y-1 rounded-lg border border-warning/20 bg-warning/10 px-4 py-3 text-sm text-warning',
        className,
      )}
    >
      <p className="font-medium">{m.orgs_off_title()}</p>
      <p className="text-foreground/80">
        <Rich
          text={m.orgs_off_body({ setting: 'HEARTHKEY_ORGANIZATIONS' })}
          tags={{ code: (s) => <code dir="ltr">{s}</code> }}
        />
      </p>
    </div>
  );
}

/** Beside a control that is off while organizations are turned off: why. */
export function OrganizationsOffReason({ className }: { className?: string }) {
  return (
    <span data-slot="organizations-off-reason" className={cn('text-sm text-accent', className)}>
      {m.orgs_off_reason()}
    </span>
  );
}
