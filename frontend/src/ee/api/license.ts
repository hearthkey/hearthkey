import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from '@/lib/api';
import type { License, LicenseKeyRequest } from './types';

// The instance's licence: the key an instance admin enters, the lease the
// licence service answers with, and the last check-in. Instance admins only;
// the key is sent and never read back.

const licensePath = `${base}/instance/license`;

export const licenseQueryOptions = queryOptions({
  queryKey: ['license'],
  queryFn: () => api<License>(licensePath),
});

/** Stores a key and checks in with it at once; the answer is the licence that came of it. */
export function setLicenseKey(key: string) {
  const body: LicenseKeyRequest = { key };
  return send<License>('PUT', licensePath, body);
}

export function removeLicenseKey() {
  return send<void>('DELETE', licensePath);
}

/** Checks in now. A failure is recorded in `lastCheckIn` as well as answered. */
export function checkInLicense() {
  return post<License>(`${licensePath}:check-in`);
}
