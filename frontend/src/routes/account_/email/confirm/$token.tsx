import { createFileRoute, redirect } from '@tanstack/react-router';
import { holdLinkToken } from '@/lib/linkToken';

/**
 * Where the email-change link lands (D05): the token comes out of the path and
 * the router redirects to `/account/email/confirm`, which is the page. Nothing
 * here renders and nothing is confirmed, so opening the link (a mail scanner,
 * a prefetch) never spends it by itself.
 */
export const Route = createFileRoute('/account_/email/confirm/$token')({
  beforeLoad: ({ params }) => {
    holdLinkToken('email-change', params.token);
    throw redirect({ to: '/account/email/confirm', replace: true });
  },
});
