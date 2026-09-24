import { queryOptions } from '@tanstack/react-query';
import type { Session } from '../session';
import { ApiError, api, base, send } from './client';

/**
 * Two-step verification, passkeys, recovery codes and step-up (D06, P2 §6):
 * everything the Security card on `/account` reads and writes, and the
 * second step and required set-up the sign-in page finishes with.
 *
 * Nothing here caches a secret. `startTotpSetup`, `confirmTotp`,
 * `addPasskey` and `regenerateRecoveryCodes` return a value that is shown
 * once and never asked for again, so every one of them is a mutation: its
 * answer belongs to the dialog that asked, in component state, and never in
 * the query cache. Only `accountMfaQueryOptions`, which carries no secret,
 * is a query.
 */

/** One registered passkey. `synced` is the credential's backup state: true
 * for one a password manager or platform account carries between devices,
 * false for one that never leaves the device it was made on. */
export interface Passkey {
  id: string;
  name: string;
  synced: boolean;
  createdAt: string;
  lastUsedAt: string | null;
}

export interface TotpEnrolment {
  confirmedAt: string;
  lastUsedAt: string | null;
}

export interface AccountMfaState {
  /** Whether the person has any second factor at all. */
  enabled: boolean;
  /** Whether instance policy currently requires one of them. */
  requiredByPolicy: boolean;
  /** False when the server has no HTTPS public URL to bind credentials to. */
  passkeysAvailable: boolean;
  totp: TotpEnrolment | null;
  passkeys: Passkey[];
  recoveryCodesRemaining: number;
}

/** The base32 secret and the `otpauth://` URI the browser draws as a QR code.
 * Shown once, held in component state, never written anywhere. */
export interface TotpSetup {
  secret: string;
  otpauthUri: string;
}

/** The ten codes a first factor earns, or null when the person already had one. */
export interface RecoveryCodesResult {
  recoveryCodes: string[] | null;
}

export const accountMfaKey = ['account', 'mfa'];

/**
 * The whole Security card in one request: the authenticator, every passkey
 * and how many recovery codes are left. `GET /account/passkeys` returns the
 * same list on its own and is not called here, so one key covers the card and
 * every mutation on it invalidates that one key.
 */
export const accountMfaQueryOptions = queryOptions({
  queryKey: accountMfaKey,
  queryFn: () => api<AccountMfaState>(`${base}/account/mfa`),
});

/** Starts enrolment and returns the secret once. Starting twice replaces the
 * pending secret; 409 `totp_already_enabled` while one is confirmed. */
export function startTotpSetup() {
  return send<TotpSetup>('POST', `${base}/account/mfa/totp`);
}

/** Turns the pending secret on. Carries the ten recovery codes when this is
 * the person's first factor, and `null` when it is not. */
export function confirmTotp(code: string) {
  return send<RecoveryCodesResult>('POST', `${base}/account/mfa/totp:confirm`, { code });
}

/** 204 whether or not there was an authenticator, so the control is safe to
 * repeat. It takes the recovery codes with it when it removes the last factor. */
export function removeTotp() {
  return send<void>('DELETE', `${base}/account/mfa/totp`);
}

/** WebAuthn creation options, already JSON-serialised the standard way. */
export function passkeyRegistrationOptions() {
  return send<{ publicKey: unknown }>('POST', `${base}/account/passkeys/options`);
}

export function addPasskey(input: { credential: unknown; name: string }) {
  return send<{ passkey: Passkey } & RecoveryCodesResult>(
    'POST',
    `${base}/account/passkeys`,
    input,
  );
}

export function renamePasskey(id: string, name: string) {
  return send<Passkey>('PATCH', `${base}/account/passkeys/${encodeURIComponent(id)}`, { name });
}

export function removePasskey(id: string) {
  return send<void>('DELETE', `${base}/account/passkeys/${encodeURIComponent(id)}`);
}

/** Replaces all ten codes. 409 `mfa_method_unavailable` with no factor at
 * all, since codes recover a factor rather than being one. */
export function regenerateRecoveryCodes() {
  return send<{ recoveryCodes: string[] }>('POST', `${base}/account/mfa/recovery-codes:regenerate`);
}

// The second step of a sign-in, and the set-up a server that requires two-step
// verification asks a person to do inside it (P2 §6). Every one of these
// carries the `mfaToken` the password step answered with: it is not a session,
// it is spent by the call that succeeds, and five wrong codes burn it — after
// which every one of them answers 400 `mfa_token_invalid` and the person
// starts again from their password.

/** The ten codes a first factor earns, with the session that set it up. */
export type SignedInWithCodes = Session & { recoveryCodes: string[] };

/** A code from the authenticator app. 400 `mfa_code_invalid`, params
 * `attemptsLeft`, for a wrong one. */
export function mfaTotp(input: { mfaToken: string; code: string }) {
  return send<Session>('POST', `${base}/auth/mfa/totp`, { ...input, cookie: true });
}

/** One of the ten recovery codes, spent by using it. The answer says how many
 * are left, which is what the account page's banner reports. */
export function mfaRecovery(input: { mfaToken: string; code: string }) {
  return send<Session & { recoveryCodesRemaining: number }>('POST', `${base}/auth/mfa/recovery`, {
    ...input,
    cookie: true,
  });
}

export function mfaPasskeyOptions(mfaToken: string) {
  return send<{ publicKey: unknown }>('POST', `${base}/auth/mfa/passkey/options`, { mfaToken });
}

export function mfaPasskey(input: { mfaToken: string; credential: unknown }) {
  return send<Session>('POST', `${base}/auth/mfa/passkey`, { ...input, cookie: true });
}

/**
 * Signing in with a passkey alone: no email, no password, no second step. A
 * discoverable credential with user verification is possession plus a
 * biometric or a PIN, so it is the whole sign-in (D06). The `challengeId` is
 * the counterpart of an `mfaToken` and answers `mfa_token_invalid` when it is
 * unknown, spent or expired.
 */
export function passkeyLoginOptions() {
  return send<{ challengeId: string; publicKey: unknown }>('POST', `${base}/auth/passkey/options`);
}

export function passkeyLogin(input: { challengeId: string; credential: unknown }) {
  return send<Session>('POST', `${base}/auth/passkey`, { ...input, cookie: true });
}

/** Starts an authenticator inside the sign-in. The secret is shown once and
 * held in component state, exactly as on the account page. */
export function enrollTotpSetup(mfaToken: string) {
  return send<TotpSetup>('POST', `${base}/auth/mfa/enroll/totp`, { mfaToken });
}

/** Turns it on and hands over both the session and the ten recovery codes. */
export function enrollTotpConfirm(input: { mfaToken: string; code: string }) {
  return send<SignedInWithCodes>('POST', `${base}/auth/mfa/enroll/totp:confirm`, {
    ...input,
    cookie: true,
  });
}

export function enrollPasskeyOptions(mfaToken: string) {
  return send<{ publicKey: unknown }>('POST', `${base}/auth/mfa/enroll/passkey/options`, {
    mfaToken,
  });
}

export function enrollPasskey(input: { mfaToken: string; credential: unknown; name: string }) {
  return send<SignedInWithCodes>('POST', `${base}/auth/mfa/enroll/passkey`, {
    ...input,
    cookie: true,
  });
}

// Step-up. Adding or removing a factor, making new recovery codes, and
// changing the password or the email all need the session to have re-proved
// itself in the last ten minutes; signing in does not count. A route that
// needs it answers 403 `step_up_required`.

export interface SteppedUp {
  steppedUpUntil: string;
}

/** What the session must show to step up: which methods the server accepts,
 * and whether a code is wanted beside the password. */
export interface StepUpRequirement {
  methods: string[];
  totpRequired: boolean;
}

/**
 * Reads a failure as a demand to step up, or null for any other failure.
 * `methods` is `["password"]` today and gains `"passkey"` once the server
 * serves one; an answer that names none is read as a password, which is the
 * one method every account has.
 */
export function stepUpRequirement(error: unknown): StepUpRequirement | null {
  if (!(error instanceof ApiError) || error.code !== 'step_up_required') return null;
  const named = Array.isArray(error.params.methods)
    ? error.params.methods.filter((method): method is string => typeof method === 'string')
    : [];
  return {
    methods: named.length > 0 ? named : ['password'],
    totpRequired: error.params.totpRequired === true,
  };
}

/** The password, plus a code when an authenticator is enrolled. Sending no
 * code where one is enrolled is 400 `mfa_code_invalid`; a wrong password is
 * 401 `current_password_incorrect`. */
export function stepUp(input: { password: string; code?: string }) {
  return send<SteppedUp>('POST', `${base}/auth/step-up`, input);
}

export function stepUpPasskeyOptions() {
  return send<{ publicKey: unknown }>('POST', `${base}/auth/step-up/passkey/options`);
}

export function stepUpWithPasskey(credential: unknown) {
  return send<SteppedUp>('POST', `${base}/auth/step-up/passkey`, { credential });
}
