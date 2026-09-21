import { useEffect, useState } from 'react'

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
let recoveryCodesRemaining: number | null = null

/** For the sign-in page, just before it navigates. */
export function holdRecoveryNotice(remaining: number): void {
  recoveryCodesRemaining = remaining
}

/** The notice, if this page load carries one. */
export function peekRecoveryNotice(): number | null {
  return recoveryCodesRemaining
}

/** Empties the slot: the banner is shown once, and a test starts empty. */
export function clearSignInNotice(): void {
  recoveryCodesRemaining = null
}

/**
 * The notice for a page: read once as the page mounts, so emptying the slot
 * cannot pull it out from under a re-render, and emptied there, so leaving
 * the page and coming back does not show it again.
 */
export function useRecoveryNotice(): number | null {
  const [remaining] = useState(peekRecoveryNotice)
  useEffect(() => clearSignInNotice(), [])
  return remaining
}
