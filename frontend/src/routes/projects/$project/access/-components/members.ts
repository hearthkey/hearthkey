import type { Membership, ProjectRole, RoleAssignmentRequest } from '@/lib/api';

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
export function roleInput(
  slug: string,
  roles: ProjectRole[],
  range: string,
): RoleAssignmentRequest {
  const role = roles.find((r) => r.slug === slug);
  const input: RoleAssignmentRequest =
    role && !role.builtIn && role.id ? { role: 'custom', customRoleId: role.id } : { role: slug };
  if (range) input.temporaryRange = range;
  return input;
}

/**
 * The open tab's part of the page's address (P2 §9): its search text, its role
 * filter and its page, and how to change each. A tab that is not open gets
 * none of them, since the parameters belong to the tab that is.
 */
export interface TabAddress {
  search?: string;
  /** A role's slug the project has; absent for every role. */
  role?: string;
  cursor?: string;
  /** Replaces the entry with this search text, back at the first page. */
  onSearch: (text: string | undefined) => void;
  /** Replaces the entry with this role (empty for every one), back at the first page. */
  onRole: (role: string) => void;
  /** Moves to the page `cursor` starts, pushing an entry unless `replace`. */
  onCursor: (cursor: string | undefined, replace: boolean) => void;
}
