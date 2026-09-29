import { queryOptions } from '@tanstack/react-query';
import { api, base } from './client';
import type { ServerStatus } from './types';

/**
 * `GET /status`, as one shape on one cache entry: what the server is, and the
 * three facts about how it is configured that decide what the sign-in page,
 * `/account` and `/admin/settings` offer.
 */
export const statusQueryOptions = queryOptions({
  queryKey: ['status'],
  queryFn: () => api<ServerStatus>(`${base}/status`),
  refetchInterval: 15_000,
});
