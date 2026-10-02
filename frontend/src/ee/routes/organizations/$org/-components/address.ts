import type { UserStatus } from '@/lib/api';

/** The organization page's tabs, as the address names them; absent is the first one shown. */
export const orgTabs = [
  'projects',
  'people',
  'identities',
  'groups',
  'access',
  'roles',
  'policy',
  'audit',
  'settings',
] as const;

export type OrgTab = (typeof orgTabs)[number];

/** What the organization page's address holds: the open tab, and that tab's table. */
export interface OrgPageAddress {
  tab?: OrgTab;
  search?: string;
  cursor?: string;
  /** People: the status shown. */
  status?: UserStatus;
  /** Groups: the open group's slug. */
  group?: string;
  /** Access: the kind of member shown, and the role its table is narrowed to. */
  kind?: 'users' | 'identities' | 'groups';
  role?: string;
}

/**
 * The open tab's part of the address, and how to change it. A tab that is
 * not open gets none of it: the parameters belong to the tab that is.
 */
export interface OrgTabAddress {
  search?: string;
  cursor?: string;
  /** Replaces the entry with this search text, back at the first page. */
  onSearch: (text: string | undefined) => void;
  /** Moves to the page `cursor` starts, pushing an entry unless `replace`. */
  onCursor: (cursor: string | undefined, replace: boolean) => void;
}
