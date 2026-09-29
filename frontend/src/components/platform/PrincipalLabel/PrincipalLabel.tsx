import { IdCardIcon, UsersIcon } from 'lucide-react';
import { Avatar, Badge } from '@/components/primitive';
import type { MemberKind, UserStatus } from '@/lib/api';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

/** A person, a machine identity or a group, as a member list names one. */
type PrincipalLabelProps = {
  kind: MemberKind;
  name: string;
  /** Users only: their photo, when they have one. Initials otherwise. */
  photoUrl?: string | null;
  /** Users only: a disabled or invited person is marked, and greyed. */
  status?: UserStatus;
  /** Groups only: the slug and how many principals it holds. */
  slug?: string;
  memberCount?: number;
  className?: string;
};

/** The square mark an identity and a group get instead of a round avatar. */
function SquareMark({ kind }: { kind: 'identity' | 'group' }) {
  return (
    <span
      aria-hidden="true"
      data-slot="principal-mark"
      className="inline-flex size-8 shrink-0 items-center justify-center rounded-md bg-border text-accent [&>svg]:size-4"
    >
      {kind === 'identity' ? <IdCardIcon /> : <UsersIcon />}
    </span>
  );
}

/**
 * Never shows an email: a member list says who someone is, and the directory
 * search in "Add people" is the only place a project admin sees an address.
 */
function PrincipalLabel({
  kind,
  name,
  photoUrl,
  status = 'active',
  slug,
  memberCount,
  className,
}: PrincipalLabelProps) {
  const dimmed = status === 'disabled';
  return (
    <span
      data-slot="principal-label"
      className={cn('inline-flex min-w-0 items-center gap-2', className)}
    >
      {kind === 'user' ? <Avatar name={name} photoUrl={photoUrl} /> : <SquareMark kind={kind} />}
      <span className="min-w-0">
        <span className="flex min-w-0 items-center gap-2">
          <bdi className={cn('truncate font-medium', dimmed && 'text-muted')}>{name}</bdi>
          {status === 'disabled' ? (
            <Badge variant="shaded">{m.access_person_disabled()}</Badge>
          ) : null}
          {status === 'invited' ? <Badge variant="info">{m.access_person_invited()}</Badge> : null}
        </span>
        {kind === 'group' && slug !== undefined ? (
          <span className="flex items-center gap-2 text-xs text-accent">
            <bdi dir="ltr" className="font-mono">
              {slug}
            </bdi>
            {memberCount === undefined ? null : (
              <span>{m.access_group_members({ count: memberCount })}</span>
            )}
          </span>
        ) : null}
      </span>
    </span>
  );
}

export { PrincipalLabel };
export type { PrincipalLabelProps };
