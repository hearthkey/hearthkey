import { useEffect, useState } from 'react';

/**
 * The single-use tokens that arrive in a path: an invitation, a password
 * reset, an email change. One slot each, because only one such link can be
 * open at a time and a second arrival should replace the first.
 */
export type LinkKind = 'invitation' | 'password-reset' | 'email-change';

/**
 * Where a single-use link token lives between the route that reads it out of
 * the path and the page that spends it.
 *
 * A link in an email opens `/invite/$token`; that route puts the token here
 * and redirects — through the router, with `replace` — to the bare `/invite`,
 * which is a real route of its own. The token is therefore gone from the
 * address bar, from the history list and from anything derived from either (a
 * Referer, a synced-history service) by the time the page renders, and the
 * router is the one doing the rewriting, so it re-matches the tokenless path
 * on purpose instead of being surprised by it.
 *
 * Module scope, never storage: a reload starts with empty slots, so a reloaded
 * page shows the dead-link panel and the person opens the mail again. That is
 * the intended trade (D04, M7.2) and the reason a token cannot be recovered
 * from a browser that merely has the URL.
 */
const held = new Map<LinkKind, string>();

/** For the `$token` route's `beforeLoad`, just before it redirects. */
export function holdLinkToken(kind: LinkKind, token: string): void {
  held.set(kind, token);
}

/** The held token, if the page was reached through its link this page load. */
export function peekLinkToken(kind: LinkKind): string | undefined {
  return held.get(kind);
}

/** Empties one slot. The page does this when it unmounts. */
export function releaseLinkToken(kind: LinkKind): void {
  held.delete(kind);
}

/** Empties every slot; for a test setting up a fresh page load. */
export function clearLinkTokens(): void {
  held.clear();
}

/**
 * The held token for a page, taken once so that releasing the slot cannot
 * pull it out from under a re-render, and released when the page goes away.
 * `undefined` means there is nothing to spend: the dead-link panel.
 */
export function useLinkToken(kind: LinkKind): string | undefined {
  const [token] = useState(() => peekLinkToken(kind));
  useEffect(() => () => releaseLinkToken(kind), [kind]);
  return token;
}
