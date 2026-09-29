import { queryOptions } from '@tanstack/react-query';
import { api } from './client';
import { maxLimit, maxPages, pageQuery } from './paging';
import type { PageAt, PageInfo } from './paging';
import { projectKey, projectPath } from './projects';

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

const rootPath = '/';

/** Every overview query of one project, at any folder: a write anywhere in it can change one. */
export const overviewKey = (project: string) => projectKey(project, 'overview');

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

const overviewPath = (project: string) => `${projectPath(project)}/secrets:overview`;

const overviewQuery = (filters: OverviewFilters, at?: Partial<PageAt>) =>
  pageQuery({ path: filters.path, search: filters.search, env: filters.env }, at);

/** One page of the secrets table: one folder's rows, compared across every environment. */
export const overviewQueryOptions = (project: string, params: OverviewFilters & PageAt) =>
  queryOptions({
    queryKey: projectKey(project, 'overview', params.path || rootPath, params),
    queryFn: async (): Promise<Overview> => {
      const r = await api<Overview>(`${overviewPath(project)}?${overviewQuery(params, params)}`);
      return { ...r, offset: r.offset ?? 0, prevCursor: r.prevCursor ?? null };
    },
  });

/**
 * One key's row in one folder, found wherever it falls in the folder's pages:
 * what the side panel needs when the key it names is not on the page on screen
 * (another page, a filter that hides it, a reload straight onto the panel).
 * The server's `search` is a substring, so this asks for that and keeps the
 * exact match, following the cursor past any near misses. Null when no
 * environment the caller may describe holds it.
 */
export const overviewKeyQueryOptions = (project: string, path: string, key: string) =>
  queryOptions({
    queryKey: projectKey(project, 'overview', path, 'key', key),
    queryFn: async (): Promise<OverviewKey | null> => {
      let cursor: string | null = null;
      for (let page = 0; page < maxPages; page++) {
        const r: Overview = await api<Overview>(
          `${overviewPath(project)}?${overviewQuery({ path, search: key, env: [] }, { limit: maxLimit, cursor })}`,
        );
        const found = r.keys.find((row) => row.key === key);
        if (found) return found;
        cursor = r.nextCursor;
        if (!cursor) return null;
      }
      throw new Error(`the overview of ${path} did not end after ${maxPages} pages`);
    },
  });
