import { useEffect, useState } from 'react';

/**
 * What a sign-in wants the page it lands on to say. Today there is one such
 * thing: signing in with a recovery code sends the person to Account ›
 * Security with a banner saying how many are left and offering to set the
 * authenticator up again (M7.1).
 *
 * Module scope, like `linkToken.ts`, and for a related reason: it is read
 * once, by the next page this browser renders, and a reload should not bring
 * it back. It is deliberately not the URL, not history state and not storage
 * — a banner about a sign-in has no business outliving it, and nothing here
 * decides anything about access.
 */
let recoveryCodesRemaining: number | null = null;

/**
 * Whether a finished second step should land on Account › Security rather
 * than where the person was going, holding the banner for it when it should
 * (M7.1). Signing in with one of ten single-use codes is the one case: the
 * thing to do next is set a factor up again.
 */
export function recoverySignIn(method: string, remaining = 0): boolean {
  if (method !== 'recovery') return false;
  recoveryCodesRemaining = remaining;
  return true;
}

/** The notice, if this page load carries one. */
export function peekRecoveryNotice(): number | null {
  return recoveryCodesRemaining;
}

/** Empties the slot: the banner is shown once, and a test starts empty. */
export function clearSignInNotice(): void {
  recoveryCodesRemaining = null;
}

/**
 * The notice for a page: read once as the page mounts, so emptying the slot
 * cannot pull it out from under a re-render, and emptied there, so leaving
 * the page and coming back does not show it again.
 */
export function useRecoveryNotice(): number | null {
  const [remaining] = useState(peekRecoveryNotice);
  useEffect(() => clearSignInNotice(), []);
  return remaining;
}
