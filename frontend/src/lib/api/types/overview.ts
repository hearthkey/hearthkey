import type { PageInfo } from './paging';

// What keys exist where (D07), compared across every environment of one
// project, one folder at a time: the secrets page's table. Names only: no
// value ever crosses environments in this call, which is why every field here
// is a boolean, a count or null, never a secret's contents.

export interface OverviewEnvironment {
  slug: string;
  name: string;
  /** Whether the caller can describe anything at all in this environment. */
  access: boolean;
}

/**
 * A folder of the project directly inside the path asked about, any the caller
 * may read, with how many secrets it directly holds per environment.
 */
export interface OverviewFolder {
  id: string;
  name: string;
  description: string;
  /** By environment slug: 0 where it holds nothing there, null where the caller has no access. */
  counts: Record<string, number | null>;
}

/** One key directly in the path asked about, in any environment the caller can see into. */
export interface OverviewKey {
  key: string;
  /** By environment slug: present, missing, or null for no access. */
  present: Record<string, boolean | null>;
}

/**
 * One page of one folder's rows (P2 §9): the folders first, by name, then the
 * keys, by key, one page holding either or both. `environments` is still every
 * environment of the project, and each row still covers all of them.
 */
export interface Overview extends PageInfo {
  path: string;
  environments: OverviewEnvironment[];
  /** This page's folder rows. */
  folders: OverviewFolder[];
  /** This page's key rows. */
  keys: OverviewKey[];
  /** The matching folder and key rows across every page; `totalCount` is their sum. */
  folderCount: number;
  keyCount: number;
}

/** What the secrets table narrows by. */
export interface OverviewFilters {
  /** The folder. */
  path: string;
  /** A piece of a folder's name or a key. */
  search: string;
  /**
   * The environments shown; empty for every one. A key is a row when one of
   * them holds it; folder rows do not depend on it.
   */
  env: string[];
}
