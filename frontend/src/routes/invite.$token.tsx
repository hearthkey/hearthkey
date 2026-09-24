import { createFileRoute, redirect } from '@tanstack/react-router';
import { holdLinkToken } from '@/lib/linkToken';

/**
 * Where an invitation mail lands. This route only takes the token out of the
 * path and hands it to `/invite`, which is the page: the redirect is the
 * router's own, with `replace`, so the address bar and the history list keep
 * only the tokenless path and the router re-matches it deliberately. Nothing
 * here renders, and nothing writes the token down.
 */
export const Route = createFileRoute('/invite/$token')({
  beforeLoad: ({ params }) => {
    holdLinkToken('invitation', params.token);
    throw redirect({ to: '/invite', replace: true });
  },
});
