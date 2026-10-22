import type { IssuedSession } from './auth';

// Two-step verification, passkeys, recovery codes and step-up.
// A secret in one of these answers is shown once and never cached.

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

export interface TotpEnrollment {
  confirmedAt: string;
  lastUsedAt: string | null;
}

/** `GET /account/mfa`: the whole Security card in one answer. */
export interface AccountMfa {
  /** Whether the person has any second factor at all. */
  enabled: boolean;
  /** Whether instance policy currently requires one of them. */
  requiredByPolicy: boolean;
  /** False when the server has no HTTPS public URL to bind credentials to. */
  passkeysAvailable: boolean;
  totp: TotpEnrollment | null;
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
export interface RecoveryCodes {
  recoveryCodes: string[] | null;
}

/** A fresh set of ten codes, which regenerating always answers with. */
export interface NewRecoveryCodes {
  recoveryCodes: string[];
}

/** WebAuthn creation or request options, already JSON-serialised the standard way. */
export interface PasskeyOptions {
  publicKey: unknown;
}

export interface AddPasskeyRequest {
  credential: unknown;
  name: string;
}

/** What adding a passkey answers: the passkey, and the codes when it is the first factor. */
export interface RegisteredPasskey extends RecoveryCodes {
  passkey: Passkey;
}

/** A code for the second step of a sign-in, or for enrolling inside one. */
export interface MfaCodeRequest {
  mfaToken: string;
  code: string;
}

/** A passkey assertion for the second step of a sign-in. */
export interface MfaPasskeyRequest {
  mfaToken: string;
  credential: unknown;
}

/** A passkey made inside a sign-in, with the name it is to carry. */
export interface EnrollPasskeyRequest extends MfaPasskeyRequest {
  name: string;
}

/** A sign-in finished with a recovery code, and how many are left. */
export interface RecoveredSession extends IssuedSession {
  recoveryCodesRemaining: number;
}

/** The ten codes a first factor earns, with the session that set it up. */
export interface EnrolledSession extends IssuedSession, NewRecoveryCodes {}

/** The options for signing in with a passkey alone, and the challenge they belong to. */
export interface PasskeyLoginOptions extends PasskeyOptions {
  challengeId: string;
}

export interface PasskeyLoginRequest {
  challengeId: string;
  credential: unknown;
}

/** The password, plus a code when an authenticator is enrolled. */
export interface StepUpRequest {
  password: string;
  code?: string;
}

export interface SteppedUp {
  steppedUpUntil: string;
}

/** What the session must show to step up: which methods the server accepts,
 * and whether a code is wanted beside the password. Read from the params of a
 * `step_up_required` failure. */
export interface StepUpRequirement {
  methods: string[];
  totpRequired: boolean;
}
