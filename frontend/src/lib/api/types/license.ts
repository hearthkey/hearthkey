// The licence as the organization pages' banner reads it.

/** Where the instance's licence stands. Only `licensed` and `grace` turn features on. */
export type LicenseState = 'community' | 'licensed' | 'grace' | 'lapsed';

/**
 * The licence as an organization admin may see it, on `GET /organizations`:
 * enough for the banner, nothing about the key. `lapsesAt` is set in grace.
 */
export interface LicenseBanner {
  state: LicenseState;
  lapsesAt: string | null;
}
