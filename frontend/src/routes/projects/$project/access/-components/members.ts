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
