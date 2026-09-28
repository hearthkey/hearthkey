import { queryOptions } from '@tanstack/react-query';
import { api } from './client';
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
  name: string;
  /** By environment slug: 0 where it holds nothing there, null where the caller has no access. */
  counts: Record<string, number | null>;
}

/** One key directly in the path asked about, in any environment the caller can see into. */
export interface OverviewKey {
  key: string;
  /** By environment slug: present, missing, or null for no access. */
  present: Record<string, boolean | null>;
}

export interface Overview {
  path: string;
  environments: OverviewEnvironment[];
  folders: OverviewFolder[];
  keys: OverviewKey[];
}

const rootPath = '/';

/** Every overview query of one project, at any folder: a write anywhere in it can change one. */
export const overviewKey = (project: string) => projectKey(project, 'overview');

export const overviewQueryOptions = (project: string, path: string = rootPath) =>
  queryOptions({
    queryKey: projectKey(project, 'overview', path),
    queryFn: () =>
      api<Overview>(`${projectPath(project)}/secrets:overview?path=${encodeURIComponent(path)}`),
  });
