import { useQuery } from '@tanstack/react-query';
import { statusQueryOptions } from '@/lib/api';
import type { Rule } from '@/lib/api';
import { can } from '@/lib/can';
import { m } from '@/paraglide/messages';

/** The three built-in organization roles, in the order a picker offers them. */
export const orgRoles = ['admin', 'member', 'no-access'] as const;

/**
 * What an organization role is called. `member` is "Member" here, not the
 * project role of that slug, which the role catalogue calls "Developer".
 */
export function orgRoleName(slug: string): string {
  if (slug === 'admin') return m.org_role_admin();
  if (slug === 'member') return m.org_role_member();
  if (slug === 'no-access') return m.org_role_no_access();
  return slug;
}

/**
 * Whether the licence lets an organization grow: new organizations, people,
 * identities, groups, memberships, roles and policy. Off on a community
 * server and once a licence lapses; reads, reductions and every way out stay
 * on regardless. Asked by its feature's name, never by a tier.
 */
export function useLicensedGrowth(): boolean {
  return useQuery(statusQueryOptions).data?.features.organizations ?? true;
}

/**
 * The subjects an instance admin manages in any organization without
 * joining it: its people, identities and groups, and the organization
 * itself. Its memberships, roles and policy need a membership, which
 * `:join` gives them (and records).
 */
const instanceAdminSubjects = ['organization', 'member', 'identity', 'groups'];

/**
 * What the caller may do in one organization: its resolved rules, and, for
 * an instance admin, what that role reaches without a membership. Only hides
 * controls; the server is the authority.
 */
export function organizationAbility(permissions: Rule[], isInstanceAdmin: boolean) {
  const may = (subject: string, action: string) =>
    can(permissions, subject, action) ||
    (isInstanceAdmin && instanceAdminSubjects.includes(subject));
  return {
    may,
    /** Holds this only by its rules, not by being an instance admin. */
    holds: (subject: string, action: string) => can(permissions, subject, action),
  };
}
