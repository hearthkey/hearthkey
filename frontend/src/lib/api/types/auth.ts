import type { CliLoginStatus, InstanceRole, MfaMethod, PrincipalType } from './enums';

/** The signed-in user as the server describes them. `displayName` is empty
 * unless something set one; `userLabel` is the rule for what to show. */
export interface SessionUser {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  displayName: string;
  /** Instance-wide standing: `admin` sees the Administration section. */
  instanceRole: InstanceRole;
  /** Where to fetch this person's photo, or null when they have none. */
  photoUrl: string | null;
  /** `users.locale`: null until the account page sets one (`applyServerLocale`). */
  locale: string | null;
  /**
   * Whether this person may create a project: an instance admin, or the holder
   * of a live instance privilege. The server resolves it; nothing here works
   * it out from roles or privileges.
   */
  canCreateProjects: boolean;
}

/** Who is signed in. The credential itself is an http-only cookie the browser
 * holds and sends by itself; script never sees it, so nothing here needs to
 * be persisted. Restored once per page load by asking the server (guard.ts). */
export interface Session {
  expiresAt: string;
  user: SessionUser;
}

/** The first account. `cookie` is added by the call, as on every sign-in. */
export interface SetupRequest {
  email: string;
  password: string;
  firstName: string;
  lastName: string;
  /** Sent only where `setupTokenRequired` says the server asks for one. */
  setupToken?: string;
}

export interface LoginRequest {
  email: string;
  password: string;
}

/** The second step: a password went through, and something else is wanted
 * before a session exists. No cookie was set. */
export interface MfaRequired {
  mfaRequired: true;
  /** The challenge these five minutes belong to. It is not a session and
   * cannot be presented as one; it lives in component state alone and is
   * never written to a URL, history state, storage or a query cache. */
  mfaToken: string;
  methods: MfaMethod[];
  expiresIn: number;
}

/** Policy requires a second factor and this account has none: it sets one up
 * inside the sign-in and receives its session at the end of that (D06). */
export interface MfaEnrollmentRequired {
  mfaEnrollmentRequired: true;
  mfaToken: string;
  methods: MfaMethod[];
  expiresIn: number;
}

/**
 * One of the three shapes `POST /auth/login` answers with (P2 §6), and the
 * same three `POST /invitations/{token}:accept` answers with, which is why
 * both pages share the panels that finish them.
 */
export type LoginResult = Session | MfaRequired | MfaEnrollmentRequired;

export interface ChangePasswordRequest {
  currentPassword: string;
  newPassword: string;
}

export interface Me extends SessionUser {
  type: PrincipalType;
  name: string;
  /** What this session proved when it was made: `pwd`, and whatever second step went with it. */
  authMethods: string[];
  tokenExpiresAt: string;
}

/**
 * A browser login started by the CLI, awaiting a decision. `label` is what
 * the terminal said about itself; `startedFrom` and `viewedFrom` are the
 * addresses the server saw the request and this page load come from.
 */
export interface CliLogin {
  id: string;
  label: string;
  startedFrom: string;
  viewedFrom: string;
  status: CliLoginStatus;
  createdAt: string;
  expiresAt: string;
}
