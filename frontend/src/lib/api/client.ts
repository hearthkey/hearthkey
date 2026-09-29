import { clearSession } from '../session';

/**
 * Non-2xx response from the server, carrying its JSON error envelope when
 * present. `message` is the server's English, written for developers and logs;
 * nothing shows it to a person. `params` carries the values a translated
 * sentence needs (a limit, a rejected pattern, a retry delay).
 */
export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
    public readonly params: Record<string, unknown> = {},
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

/** One coded failure, as the server words it: the body of an error envelope, or a warning on a write. */
export interface ErrorBody {
  code: string;
  message: string;
  params?: Record<string, unknown>;
}

interface ErrorEnvelope {
  error?: Partial<ErrorBody>;
}

/**
 * fetch wrapper for the Hearthkey API. Relative paths are proxied to the
 * backend in dev. The browser attaches the http-only session cookie itself;
 * a 401 that says the session is gone clears what we remember of it.
 */
export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {
    Accept: 'application/json',
    'Content-Type': 'application/json',
    ...(init?.headers as Record<string, string> | undefined),
  };
  const res = await fetch(path, { credentials: 'same-origin', ...init, headers });
  if (!res.ok) {
    let envelope: ErrorEnvelope = {};
    try {
      envelope = (await res.json()) as ErrorEnvelope;
    } catch {
      // body was not JSON
    }
    if (res.status === 401 && envelope.error?.code === 'unauthorized') {
      clearSession();
    }
    throw new ApiError(
      res.status,
      envelope.error?.code ?? 'http_error',
      envelope.error?.message ?? res.statusText,
      envelope.error?.params ?? {},
    );
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

/** The verbs every area file writes its calls with. */
export function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  return api<T>(path, { method, body: body === undefined ? undefined : JSON.stringify(body) });
}

export const post = <T>(path: string, body?: unknown) => send<T>('POST', path, body);

/**
 * The one shape of request that is not JSON: bytes, with the type they are.
 * `PUT /account/photo` takes the image itself as the body (D05), and the
 * server decides the format by sniffing those bytes rather than believing
 * this header. Everything else — the session cookie, the same-origin
 * credentials, the coded error envelope — is `api()`'s, so a raw body differs
 * from every other call in exactly one way.
 */
export function sendBytes<T>(
  method: string,
  path: string,
  body: Blob,
  contentType: string,
): Promise<T> {
  return api<T>(path, { method, body, headers: { 'Content-Type': contentType } });
}

/** Base path of every route in this client. */
export const base = '/api/v1';

/** A person or a machine identity, as the server names one. */
export interface Principal {
  type: 'user' | 'identity';
  id: string;
}

/** How a user appears to anyone who is not an instance admin. */
export interface PersonRef {
  id: string;
  email: string;
  name: string;
  photoUrl: string | null;
  status: 'invited' | 'active' | 'disabled';
}
