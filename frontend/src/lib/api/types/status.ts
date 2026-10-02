/**
 * Everything `GET /status` answers, as one shape on one cache entry: what the
 * server is, and the three facts about how it is configured that decide what
 * the sign-in page, `/account` and `/admin/settings` offer.
 */
export interface ServerStatus {
  name: string;
  version: string;
  commit: string;
  date: string;
  uptime: string;
  database: 'ok' | 'unavailable';
  /** Bundled web UI version, 'none' when the server was built without one. */
  ui: string;
  /** Where the web UI is served when it is not the API origin. */
  webUrl?: string;
  /** True until the admin account exists. */
  setupRequired: boolean;
  /**
   * Whether setup also asks for the token the server derived from its root
   * key, so the page asks for it rather than collecting a password the server
   * will refuse. It never carries the token itself.
   */
  setupTokenRequired: boolean;
  dataKeyVersion: number;
  /** The address links in mail are built from; empty when none is set. */
  publicUrl: string;
  /** Whether the server can send mail at all: without it, no link is mailed. */
  mailConfigured: boolean;
  /** Passkeys need a public URL over HTTPS; without one they are absent, not broken. */
  passkeysAvailable: boolean;
  /** A licence is held and in force (licensed or in its grace period). No tier, id or date. */
  licensed: boolean;
  /** The licensed features, one boolean each; false without a licence and once it lapses. */
  features: LicensedFeatures;
}

/** What a licence turns on, by name: a page asks about its feature, never a tier. */
export interface LicensedFeatures {
  organizations: boolean;
}
