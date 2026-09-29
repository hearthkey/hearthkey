import { queryOptions } from '@tanstack/react-query';
import { ApiError, api, base, send } from './client';
import type {
  AccountMfa,
  AddPasskeyRequest,
  EnrollPasskeyRequest,
  EnrolledSession,
  MfaCodeRequest,
  MfaPasskeyRequest,
  NewRecoveryCodes,
  Passkey,
  PasskeyLoginOptions,
  PasskeyLoginRequest,
  PasskeyOptions,
  RecoveredSession,
  RecoveryCodes,
  RegisteredPasskey,
  Session,
  SteppedUp,
  StepUpRequest,
  StepUpRequirement,
  TotpSetup,
} from './types';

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

export const accountMfaKey = ['account', 'mfa'];

/**
 * The whole Security card in one request: the authenticator, every passkey
 * and how many recovery codes are left. `GET /account/passkeys` returns the
 * same list on its own and is not called here, so one key covers the card and
 * every mutation on it invalidates that one key.
 */
export const accountMfaQueryOptions = queryOptions({
  queryKey: accountMfaKey,
  queryFn: () => api<AccountMfa>(`${base}/account/mfa`),
});

/** Starts enrolment and returns the secret once. Starting twice replaces the
 * pending secret; 409 `totp_already_enabled` while one is confirmed. */
export function startTotpSetup() {
  return send<TotpSetup>('POST', `${base}/account/mfa/totp`);
}

/** Turns the pending secret on. Carries the ten recovery codes when this is
 * the person's first factor, and `null` when it is not. */
export function confirmTotp(code: string) {
  return send<RecoveryCodes>('POST', `${base}/account/mfa/totp:confirm`, { code });
}

/** 204 whether or not there was an authenticator, so the control is safe to
 * repeat. It takes the recovery codes with it when it removes the last factor. */
export function removeTotp() {
  return send<void>('DELETE', `${base}/account/mfa/totp`);
}

/** WebAuthn creation options, already JSON-serialised the standard way. */
export function passkeyRegistrationOptions() {
  return send<PasskeyOptions>('POST', `${base}/account/passkeys/options`);
}

export function addPasskey(input: AddPasskeyRequest) {
  return send<RegisteredPasskey>('POST', `${base}/account/passkeys`, input);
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
  return send<NewRecoveryCodes>('POST', `${base}/account/mfa/recovery-codes:regenerate`);
}

// The second step of a sign-in, and the set-up a server that requires two-step
// verification asks a person to do inside it (P2 §6). Every one of these
// carries the `mfaToken` the password step answered with: it is not a session,
// it is spent by the call that succeeds, and five wrong codes burn it — after
// which every one of them answers 400 `mfa_token_invalid` and the person
// starts again from their password.

/** A code from the authenticator app. 400 `mfa_code_invalid`, params
 * `attemptsLeft`, for a wrong one. */
export function mfaTotp(input: MfaCodeRequest) {
  return send<Session>('POST', `${base}/auth/mfa/totp`, { ...input, cookie: true });
}

/** One of the ten recovery codes, spent by using it. The answer says how many
 * are left, which is what the account page's banner reports. */
export function mfaRecovery(input: MfaCodeRequest) {
  return send<RecoveredSession>('POST', `${base}/auth/mfa/recovery`, {
    ...input,
    cookie: true,
  });
}

export function mfaPasskeyOptions(mfaToken: string) {
  return send<PasskeyOptions>('POST', `${base}/auth/mfa/passkey/options`, { mfaToken });
}

export function mfaPasskey(input: MfaPasskeyRequest) {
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
  return send<PasskeyLoginOptions>('POST', `${base}/auth/passkey/options`);
}

export function passkeyLogin(input: PasskeyLoginRequest) {
  return send<Session>('POST', `${base}/auth/passkey`, { ...input, cookie: true });
}

/** Starts an authenticator inside the sign-in. The secret is shown once and
 * held in component state, exactly as on the account page. */
export function enrollTotpSetup(mfaToken: string) {
  return send<TotpSetup>('POST', `${base}/auth/mfa/enroll/totp`, { mfaToken });
}

/** Turns it on and hands over both the session and the ten recovery codes. */
export function enrollTotpConfirm(input: MfaCodeRequest) {
  return send<EnrolledSession>('POST', `${base}/auth/mfa/enroll/totp:confirm`, {
    ...input,
    cookie: true,
  });
}

export function enrollPasskeyOptions(mfaToken: string) {
  return send<PasskeyOptions>('POST', `${base}/auth/mfa/enroll/passkey/options`, {
    mfaToken,
  });
}

export function enrollPasskey(input: EnrollPasskeyRequest) {
  return send<EnrolledSession>('POST', `${base}/auth/mfa/enroll/passkey`, {
    ...input,
    cookie: true,
  });
}

// Step-up. Adding or removing a factor, making new recovery codes, and
// changing the password or the email all need the session to have re-proved
// itself in the last ten minutes; signing in does not count. A route that
// needs it answers 403 `step_up_required`.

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
export function stepUp(input: StepUpRequest) {
  return send<SteppedUp>('POST', `${base}/auth/step-up`, input);
}

export function stepUpPasskeyOptions() {
  return send<PasskeyOptions>('POST', `${base}/auth/step-up/passkey/options`);
}

export function stepUpWithPasskey(credential: unknown) {
  return send<SteppedUp>('POST', `${base}/auth/step-up/passkey`, { credential });
}
