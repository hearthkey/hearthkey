import { queryOptions } from '@tanstack/react-query';
import { api } from './client';
import { projectKey, projectPath } from './projects';

// The overview grid (D07): what keys exist where, compared across every
// environment of one project, one folder at a time. Names only: no value ever
// crosses environments in this call, which is why every field here is a
// boolean, a count or null, never a secret's contents.

export interface OverviewEnvironment {
  slug: string;
  name: string;
  /** Whether the caller can describe anything at all in this environment. */
  access: boolean;
}

/** A subfolder of the path asked about, with how many secrets it directly holds per environment. */
export interface OverviewFolder {
  name: string;
  /** By environment slug; null where the caller cannot describe this folder there. */
  counts: Record<string, number | null>;
}

/** One key directly in the path asked about. */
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
