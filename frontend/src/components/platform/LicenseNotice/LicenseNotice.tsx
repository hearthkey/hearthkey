import type { ComponentProps, ReactNode } from 'react';
import { Badge } from '@/components/primitive';
import { cn } from '@/lib/cn';
import { fullTime, shortDate } from '@/lib/format';
import { m } from '@/paraglide/messages';
import type { LicenseBanner, LicenseState } from '@/lib/api';

const stateWords: Record<LicenseState, () => string> = {
  community: () => m.license_state_community(),
  licensed: () => m.license_state_licensed(),
  grace: () => m.license_state_grace(),
  lapsed: () => m.license_state_lapsed(),
};

const stateVariant: Record<LicenseState, ComponentProps<typeof Badge>['variant']> = {
  community: 'outline',
  licensed: 'success',
  grace: 'warning',
  lapsed: 'danger',
};

/** Where the licence stands, in a word, never by colour alone. */
export function LicenseStateBadge({ state }: { state: LicenseState }) {
  return (
    <Badge data-slot="license-state-badge" variant={stateVariant[state]}>
      {stateWords[state]()}
    </Badge>
  );
}

/**
 * The banner on the organization pages while the licence is in its grace
 * period or has lapsed: when it lapses, or that it has, and what still works.
 * Nothing at all while it is in force, or where there has never been one.
 * `action` is the way on for whoever can act on it: the licence page, for an
 * instance admin.
 */
export function LicenseNotice({
  license,
  action,
  className,
}: {
  license: LicenseBanner;
  action?: ReactNode;
  className?: string;
}) {
  if (license.state !== 'grace' && license.state !== 'lapsed') return null;
  const isGrace = license.state === 'grace';
  return (
    <div
      data-slot="license-notice"
      role="status"
      className={cn(
        'space-y-1 rounded-lg border px-4 py-3 text-sm',
        isGrace
          ? 'border-warning/20 bg-warning/10 text-warning'
          : 'border-danger/20 bg-danger/10 text-danger',
        className,
      )}
    >
      <p className="font-medium">
        {isGrace && license.lapsesAt ? (
          <>
            {m.license_notice_grace_title({ date: shortDate(license.lapsesAt) })}{' '}
            <time dateTime={license.lapsesAt} className="sr-only">
              {fullTime(license.lapsesAt)}
            </time>
          </>
        ) : isGrace ? (
          m.license_notice_grace_title_undated()
        ) : (
          m.license_notice_lapsed_title()
        )}
      </p>
      <p className="text-foreground/80">
        {isGrace ? m.license_notice_grace_body() : m.license_notice_lapsed_body()}
      </p>
      {action ? <div className="pt-1">{action}</div> : null}
    </div>
  );
}

/** Beside a control a lapsed licence turns off: why it is off. */
export function NeedsLicense({ className }: { className?: string }) {
  return (
    <span data-slot="needs-license" className={cn('text-sm text-accent', className)}>
      {m.license_needed()}
    </span>
  );
}
