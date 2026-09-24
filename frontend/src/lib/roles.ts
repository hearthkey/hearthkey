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
