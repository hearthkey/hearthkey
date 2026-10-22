// The instance's licence: the key an instance admin enters, the lease the
// licence service answers with, and the last check-in.

/** Where the instance's licence stands. Only `licensed` and `grace` turn features on. */
export type LicenseState = 'community' | 'licensed' | 'grace' | 'lapsed';

/** What the last check-in with the licence service came to. */
export type CheckInOutcome =
  'ok' | 'revoked' | 'bound_elsewhere' | 'invalid' | 'unreachable' | 'lease_refused';

/** The three counts a check-in sends, exactly as sent. */
export interface CheckInCounts {
  organizations: number;
  activePeople: number;
  identities: number;
}

export interface LastCheckIn {
  at: string;
  outcome: CheckInOutcome;
  counts: CheckInCounts;
}

/** `GET /instance/license`. The key itself is never sent back. */
export interface License {
  state: LicenseState;
  /** Licensed or in grace: the same as `/status`. */
  licensed: boolean;
  features: { organizations: boolean };
  /** `HEARTHKEY_LICENSE_KEY` is set: the page cannot change or remove the key. */
  keyFromEnvironment: boolean;
  licenseId: string | null;
  subscriptionEndsAt: string | null;
  leaseIssuedAt: string | null;
  leaseValidUntil: string | null;
  /** When the licence service revoked the key; grace starts then. */
  revokedAt: string | null;
  /** Set in grace, and once lapsed (when the grace ended). */
  graceEndsAt: string | null;
  lastCheckIn: LastCheckIn | null;
}

export interface LicenseKeyRequest {
  key: string;
}

/**
 * The licence as an organization admin may see it, on `GET /organizations`:
 * enough for the banner, nothing about the key. `lapsesAt` is set in grace.
 */
export interface LicenseBanner {
  state: LicenseState;
  lapsesAt: string | null;
}
