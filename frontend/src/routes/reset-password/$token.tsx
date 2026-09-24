import { createFileRoute, redirect } from '@tanstack/react-router';
import { holdLinkToken } from '@/lib/linkToken';

/**
 * Where a password-reset mail lands: the token comes out of the path and the
 * router redirects to `/reset-password`, which is the page. Nothing here
 * renders, and there is no GET to check the token against first (§3) — it is
 * only validated when the new password is submitted.
 */
export const Route = createFileRoute('/reset-password/$token')({
  beforeLoad: ({ params }) => {
    holdLinkToken('password-reset', params.token);
    throw redirect({ to: '/reset-password', replace: true });
  },
});
