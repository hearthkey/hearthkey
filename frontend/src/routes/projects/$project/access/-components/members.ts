import { assignmentSlug } from '@/lib/api';
import type { Membership, ProjectRole, RoleAssignmentInput } from '@/lib/api';

/** The name of whoever a membership belongs to, for a title or a confirmation. */
export function memberName(membership: Membership): string {
  return (
    membership.user?.name ??
    membership.identity?.name ??
    membership.group?.name ??
    membership.subject.id
  );
}

/** One role, as a write names it: a built-in by slug, a custom one by id. */
export function roleInput(slug: string, roles: ProjectRole[], range: string): RoleAssignmentInput {
  const role = roles.find((r) => r.slug === slug);
  const input: RoleAssignmentInput =
    role && !role.builtIn && role.id ? { role: 'custom', customRoleId: role.id } : { role: slug };
  if (range) input.temporaryRange = range;
  return input;
}

/** Whether a membership holds a role, directly or through one of its groups. */
export const holdsRole = (membership: Membership, slug: string) =>
  membership.roles.some((role) => assignmentSlug(role) === slug) ||
  membership.viaGroups.some((group) => group.roles.includes(slug));

/**
 * The memberships a tab's search text and role filter leave. `words` says what
 * the text is matched against for that kind of member.
 */
export function narrow(
  memberships: Membership[],
  search: string,
  role: string,
  words: (membership: Membership) => (string | null | undefined)[],
): Membership[] {
  const needle = search.trim().toLowerCase();
  return memberships.filter(
    (membership) =>
      (!role || holdsRole(membership, role)) &&
      (!needle || words(membership).some((word) => word?.toLowerCase().includes(needle))),
  );
}
