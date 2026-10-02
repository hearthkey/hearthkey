import { queryOptions } from '@tanstack/react-query';
import { base } from './client';
import { fetchPage } from './paging';

// Organizations, as the open shell needs them: whether the navigation should
// offer the organization pages at all. Everything else about them is the
// enterprise pages' own.

/**
 * Whether any organization exists on the instance, deleted ones included: one
 * row of an instance admin's `?all=true` listing, its total read. An instance
 * whose licence has lapsed still has its organizations to leave or empty.
 */
export const anyOrganizationQueryOptions = queryOptions({
  queryKey: ['organizations', 'any'],
  queryFn: () =>
    fetchPage<unknown>(
      `${base}/organizations`,
      'organizations',
      { all: 'true' },
      { limit: 1, cursor: null },
    ).then((page) => page.totalCount > 0),
});
