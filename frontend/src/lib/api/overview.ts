import { queryOptions } from '@tanstack/react-query';
import { api } from './client';
import { maxLimit, maxPages, pageQuery } from './paging';
import { projectKey, projectPath } from './projects';
import type { Overview, OverviewFilters, OverviewKey, PageAt } from './types';

// What keys exist where (D07), compared across every environment of one
// project, one folder at a time: the secrets page's table. Names only: no
// value ever crosses environments in this call, which is why every field here
// is a boolean, a count or null, never a secret's contents.

const rootPath = '/';

/** Every overview query of one project, at any folder: a write anywhere in it can change one. */
export const overviewKey = (project: string) => projectKey(project, 'overview');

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
