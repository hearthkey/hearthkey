import { ApiError, describeError } from '@/lib/api';
import { m } from '@/paraglide/messages';

/**
 * Whether a failure means the half-finished sign-in is over, and the sentence
 * to say on the way back to the password step (M7.1). Null for anything the
 * panel can show and let the person try again.
 *
 * Two answers mean it: the fifth wrong code, which the server reports as a
 * wrong code with no attempts left, and `mfa_token_invalid`, which is a
 * challenge that is already spent, expired or burnt. The first is what M7.1
 * words as "Too many attempts"; the second can be any of the three and gets
 * the one sentence the catalogue gives that code.
 */
export function spentChallenge(error: unknown): string | null {
  if (!(error instanceof ApiError)) return null;
  if (error.code === 'mfa_token_invalid') return describeError(error);
  const wrongCode = error.code === 'mfa_code_invalid' || error.code === 'recovery_code_invalid';
  return wrongCode && error.params.attemptsLeft === 0 ? m.sign_in_too_many_attempts() : null;
}
