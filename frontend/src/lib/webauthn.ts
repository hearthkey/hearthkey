/**
 * WebAuthn, as much of it as the browser is willing to do itself (D06, P2 §6).
 *
 * The wire format either way is the standard JSON serialisation with
 * base64url fields, which a current browser converts for us:
 * `PublicKeyCredential.parseCreationOptionsFromJSON`,
 * `parseRequestOptionsFromJSON` and `credential.toJSON()`. Where a browser
 * has the API but not those three methods, the same conversion is done here
 * by hand, so the bytes on the wire do not depend on the browser's age.
 *
 * Nothing here stores anything. A credential is created or asserted and
 * handed straight to the caller, which posts it and forgets it.
 */

/** The fields of the JSON options that are bytes on the wire, base64url. */
interface OptionsJson {
  challenge: string;
  user?: { id: string; name: string; displayName: string };
  excludeCredentials?: { id: string; type: string; transports?: string[] }[];
  allowCredentials?: { id: string; type: string; transports?: string[] }[];
  [key: string]: unknown;
}

/** The static methods a current browser carries, which older ones do not. */
interface PublicKeyCredentialStaticJson {
  parseCreationOptionsFromJSON?: (options: unknown) => PublicKeyCredentialCreationOptions;
  parseRequestOptionsFromJSON?: (options: unknown) => PublicKeyCredentialRequestOptions;
  isConditionalMediationAvailable?: () => Promise<boolean>;
}

/**
 * The parts of a credential that a browser may or may not have, described
 * loosely on purpose: the DOM types say every one of these is there, and the
 * browsers this falls back for are exactly the ones where they are not.
 */
interface CredentialLike {
  toJSON?: () => unknown;
}

interface AttestationLike {
  attestationObject: ArrayBuffer;
  getTransports?: () => string[];
  getAuthenticatorData?: () => ArrayBuffer;
}

interface AssertionLike {
  authenticatorData: ArrayBuffer;
  signature: ArrayBuffer;
  userHandle: ArrayBuffer | null;
}

/**
 * Whether this browser can do WebAuthn at all. False in a plain HTTP page
 * that is not localhost, in an old browser, and in a test environment, where
 * the passkey controls are simply absent rather than broken.
 */
export function webauthnAvailable(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential === 'function' &&
    typeof navigator !== 'undefined' &&
    typeof navigator.credentials?.create === 'function' &&
    typeof navigator.credentials?.get === 'function'
  );
}

function fromBase64Url(value: string): ArrayBuffer {
  const padded = value.replace(/-/g, '+').replace(/_/g, '/');
  const binary = atob(padded + '='.repeat((4 - (padded.length % 4)) % 4));
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes.buffer;
}

function toBase64Url(value: ArrayBuffer | null): string | null {
  if (value === null) return null;
  const bytes = new Uint8Array(value);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

const descriptors = (list: OptionsJson['allowCredentials']) =>
  (list ?? []).map((c) => ({ ...c, id: fromBase64Url(c.id) }) as PublicKeyCredentialDescriptor);

/** The manual conversion, for a browser with `credentials.create` but no
 * `parseCreationOptionsFromJSON`: only the byte fields change. */
function creationOptionsFromJson(json: OptionsJson): PublicKeyCredentialCreationOptions {
  const options = { ...json } as unknown as PublicKeyCredentialCreationOptions;
  options.challenge = fromBase64Url(json.challenge);
  if (json.user) options.user = { ...json.user, id: fromBase64Url(json.user.id) };
  if (json.excludeCredentials) options.excludeCredentials = descriptors(json.excludeCredentials);
  return options;
}

function requestOptionsFromJson(json: OptionsJson): PublicKeyCredentialRequestOptions {
  const options = { ...json } as unknown as PublicKeyCredentialRequestOptions;
  options.challenge = fromBase64Url(json.challenge);
  if (json.allowCredentials) options.allowCredentials = descriptors(json.allowCredentials);
  return options;
}

/** The manual counterpart of `credential.toJSON()`. Fields the authenticator
 * did not give are left out rather than sent as null, which is what the
 * browser's own serialiser does. */
function credentialToJson(credential: PublicKeyCredential): unknown {
  const loose = credential as unknown as CredentialLike;
  if (typeof loose.toJSON === 'function') return loose.toJSON();

  const response = credential.response;
  const json: Record<string, unknown> = {
    id: credential.id,
    rawId: toBase64Url(credential.rawId),
    type: credential.type,
    clientExtensionResults: credential.getClientExtensionResults(),
  };
  if (credential.authenticatorAttachment) {
    json.authenticatorAttachment = credential.authenticatorAttachment;
  }
  const inner: Record<string, unknown> = {
    clientDataJSON: toBase64Url(response.clientDataJSON),
  };
  if ('attestationObject' in response) {
    const attestation = response as unknown as AttestationLike;
    inner.attestationObject = toBase64Url(attestation.attestationObject);
    inner.transports = attestation.getTransports?.() ?? [];
    // Optional in the serialisation, and what tells the naming dialog whether
    // the credential is synced or stays on this device.
    const authenticatorData = attestation.getAuthenticatorData?.();
    if (authenticatorData) inner.authenticatorData = toBase64Url(authenticatorData);
  } else {
    const assertion = response as unknown as AssertionLike;
    inner.authenticatorData = toBase64Url(assertion.authenticatorData);
    inner.signature = toBase64Url(assertion.signature);
    inner.userHandle = toBase64Url(assertion.userHandle);
  }
  json.response = inner;
  return json;
}

/** Raised when the person dismissed the browser's own prompt, or it timed
 * out. The dialog words this itself ("That did not work. Nothing was
 * added."); the server's `passkey_registration_failed` is never shown raw. */
export class PasskeyAbandoned extends Error {
  constructor() {
    super('the browser prompt was cancelled or timed out');
    this.name = 'PasskeyAbandoned';
  }
}

const abandoned = (error: unknown) =>
  error instanceof DOMException &&
  ['NotAllowedError', 'AbortError', 'TimeoutError'].includes(error.name);

/** Registers a new credential. Throws `PasskeyAbandoned` when the person
 * dismissed the prompt, and passes anything else through. */
export async function createCredential(optionsJson: unknown): Promise<unknown> {
  const statics = window.PublicKeyCredential as unknown as PublicKeyCredentialStaticJson;
  const publicKey =
    typeof statics.parseCreationOptionsFromJSON === 'function'
      ? statics.parseCreationOptionsFromJSON(optionsJson)
      : creationOptionsFromJson(optionsJson as OptionsJson);
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.create({ publicKey });
  } catch (error) {
    if (abandoned(error)) throw new PasskeyAbandoned();
    throw error;
  }
  if (!credential) throw new PasskeyAbandoned();
  return credentialToJson(credential as PublicKeyCredential);
}

/**
 * Asserts an existing credential, for signing in or for stepping up.
 *
 * `mediation: 'conditional'` is passkey autofill (D06, M7.1): the browser
 * shows no prompt of its own and offers the saved passkey in the autofill
 * list of the field marked `autocomplete="username webauthn"` instead. It
 * resolves only if the person picks one, so the call is left running while
 * the form is on screen and aborted with the `signal` when it goes away.
 */
export async function getCredential(
  optionsJson: unknown,
  options: { mediation?: CredentialMediationRequirement; signal?: AbortSignal } = {},
): Promise<unknown> {
  const statics = window.PublicKeyCredential as unknown as PublicKeyCredentialStaticJson;
  const publicKey =
    typeof statics.parseRequestOptionsFromJSON === 'function'
      ? statics.parseRequestOptionsFromJSON(optionsJson)
      : requestOptionsFromJson(optionsJson as OptionsJson);
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.get({ publicKey, ...options });
  } catch (error) {
    if (abandoned(error)) throw new PasskeyAbandoned();
    throw error;
  }
  if (!credential) throw new PasskeyAbandoned();
  return credentialToJson(credential as PublicKeyCredential);
}

/**
 * Whether this browser can offer a passkey in an autofill list. Older
 * browsers do WebAuthn but not conditional mediation, so the sign-in page
 * asks before starting one and simply leaves the autofill out where the
 * answer is no. A browser that throws is one that cannot.
 */
export async function conditionalMediationAvailable(): Promise<boolean> {
  if (!webauthnAvailable()) return false;
  const statics = window.PublicKeyCredential as unknown as PublicKeyCredentialStaticJson;
  if (typeof statics.isConditionalMediationAvailable !== 'function') return false;
  try {
    return await statics.isConditionalMediationAvailable();
  } catch {
    return false;
  }
}

/**
 * Whether the new credential is one that follows its owner between devices
 * (M6.2's "Synced") or stays on the one it was made on ("This device only"),
 * or null when the browser did not say.
 *
 * It is the backup-state flag of the authenticator data: the fifth bit of the
 * flags byte that follows the 32-byte relying-party hash. The server answers
 * the same fact as `synced` on every passkey afterwards; this reads it once,
 * from the credential itself, so the naming dialog can show the badge before
 * anything has been saved.
 */
export function credentialSynced(credentialJson: unknown): boolean | null {
  const data = (credentialJson as { response?: { authenticatorData?: unknown } } | null)?.response
    ?.authenticatorData;
  if (typeof data !== 'string') return null;
  try {
    const bytes = new Uint8Array(fromBase64Url(data));
    const flags = bytes[32];
    return flags === undefined ? null : (flags & 0x10) !== 0;
  } catch {
    return null; // not base64url after all; the badge is simply not shown
  }
}

/**
 * The name to suggest for a new passkey (M6.2). Attestation is asked for as
 * `none`, so the AAGUID that would name the authenticator model is zeroed and
 * the browser has nothing to recognise it by; what it does say is whether the
 * credential was made by this device, which is the one useful suggestion left.
 * Anything else is left for the person to type.
 */
export function suggestedPasskeyName(credentialJson: unknown, thisDevice: string): string {
  const attachment = (credentialJson as { authenticatorAttachment?: string } | null)
    ?.authenticatorAttachment;
  return attachment === 'platform' ? thisDevice : '';
}
