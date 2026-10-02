import type { Role } from '@/lib/api';
import { m } from '@/paraglide/messages';

/**
 * What a role is called on screen. The four built-in slugs are the same
 * everywhere, so their names are messages; a custom role is a row someone
 * named themselves and is shown as entered, which here is its slug until a
 * page has the role itself to hand.
 */
const builtIn: Record<string, () => string> = {
  admin: () => m.role_admin(),
  member: () => m.role_member(),
  viewer: () => m.role_viewer(),
  'no-access': () => m.role_no_access(),
};

export function roleName(slug: string): string {
  return builtIn[slug]?.() ?? slug;
}

/** Whether a role slug is one of the four the server ships. */
export const isBuiltInRole = (slug: string) => slug in builtIn;

/**
 * What an organization's own built-in role is called. `member` is "Member"
 * there, not the project role of that slug, which `roleName` calls
 * "Developer".
 */
export function organizationRoleName(slug: string): string {
  if (slug === 'admin') return m.org_role_admin();
  if (slug === 'member') return m.org_role_member();
  if (slug === 'no-access') return m.org_role_no_access();
  return slug;
}

/**
 * Whether a role in a project's list is one the project's organization
 * defines: a custom role naming its organization. Such a role is the
 * organization's to change, so the project only reads it. (`scope` does not
 * say this: it is `organization` only for an organization's own built-ins.)
 */
export const isOrganizationCustomRole = (role: Pick<Role, 'builtIn' | 'organization'>) =>
  !role.builtIn && role.organization !== null;
