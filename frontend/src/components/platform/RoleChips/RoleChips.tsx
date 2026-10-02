import { ClockIcon } from 'lucide-react';
import { Badge } from '@/components/primitive';
import { assignmentSlug } from '@/lib/api';
import type { Role, RoleAssignment } from '@/lib/api';
import { cn } from '@/lib/cn';
import { durationLeft, shortDate } from '@/lib/format';
import { isBuiltInRole, organizationRoleName, roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';

/**
 * What a role is called on screen: a built-in's name is a message keyed by its
 * slug, a custom role's is what someone named it, shown as entered.
 */
export function roleDisplayName(slug: string, roles: Role[]): string {
  const role = roles.find((r) => r.slug === slug);
  // An organization's own three roles share slugs with the project's
  // built-ins but not their names.
  if (role?.builtIn && role.scope === 'organization') return organizationRoleName(slug);
  if (isBuiltInRole(slug)) return roleName(slug);
  return role?.name ?? slug;
}

/** Whether this project no longer offers the role, so it cannot be newly assigned. */
export const isHiddenRole = (slug: string, roles: Role[]) =>
  roles.find((r) => r.slug === slug)?.hidden ?? false;

type RoleChipsProps = {
  assignments: RoleAssignment[];
  roles: Role[];
  className?: string;
};

/**
 * The roles one membership holds, as chips. A temporary grant says how long is
 * left; an expired one stays listed, struck through, until someone removes it,
 * because "who had prod access last Tuesday" is the question it answers.
 */
function RoleChips({ assignments, roles, className }: RoleChipsProps) {
  if (assignments.length === 0) {
    return <span className="text-muted">{m.access_roles_none()}</span>;
  }
  return (
    <span data-slot="role-chips" className={cn('flex flex-wrap items-center gap-1', className)}>
      {assignments.map((assignment) => {
        const slug = assignmentSlug(assignment);
        const end = assignment.temporaryAccessEndTime;
        return (
          <span key={assignment.id} className="inline-flex items-center gap-1">
            <Badge
              variant={slug === 'admin' ? 'outline' : 'shaded'}
              className={cn(assignment.expired && 'line-through')}
            >
              <bdi>{roleDisplayName(slug, roles)}</bdi>
            </Badge>
            {isHiddenRole(slug, roles) ? (
              <Badge variant="shaded">{m.access_role_hidden_mark()}</Badge>
            ) : null}
            {assignment.expired && end ? (
              <Badge variant="shaded">{m.access_role_expired({ date: shortDate(end) })}</Badge>
            ) : null}
            {assignment.isTemporary && !assignment.expired && end ? (
              <Badge variant="warning">
                <ClockIcon />
                {m.access_role_left({ time: durationLeft(end) })}
              </Badge>
            ) : null}
          </span>
        );
      })}
    </span>
  );
}

export { RoleChips };
export type { RoleChipsProps };
