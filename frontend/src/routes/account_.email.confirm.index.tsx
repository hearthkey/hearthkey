import type { FormEvent } from 'react';
import { createFileRoute, Link } from '@tanstack/react-router';
import { useMutation } from '@tanstack/react-query';
import { Button } from '@/components/primitive';
import { AuthPanel, DeadLinkPanel } from '@/components/platform';
import { ApiError, confirmEmailChange, describeError } from '@/lib/api';
import { useLinkToken } from '@/lib/linkToken';
import { m } from '@/paraglide/messages';

/**
 * The confirmation page, at a path with no token in it. It confirms and
 * returns to the account page, signed in or not, which is why it is a public
 * path (`__root.tsx`) like every other single-use link rather than a route the
 * session guard covers. Confirming is an explicit action, never fired on page
 * load. `/account/email/confirm/$token` redirects here with the token held in
 * memory (`src/lib/linkToken.ts`); no token held is a dead link.
 */
export const Route = createFileRoute('/account_/email/confirm/')({
  component: ConfirmEmailPage,
});

function DeadLink() {
  return (
    <DeadLinkPanel>
      <Button render={<Link to="/login" />} variant="outline" size="lg" isFullWidth>
        {m.dead_link_button()}
      </Button>
    </DeadLinkPanel>
  );
}

function ConfirmEmailPage() {
  const token = useLinkToken('email-change');
  if (token === undefined) return <DeadLink />;
  return <ConfirmEmailForm token={token} />;
}

function ConfirmEmailForm({ token }: { token: string }) {
  const confirm = useMutation({ mutationFn: () => confirmEmailChange(token) });
  const tokenDead =
    confirm.error instanceof ApiError && confirm.error.code === 'email_change_invalid';

  if (tokenDead) return <DeadLink />;

  if (confirm.isSuccess) {
    return (
      <AuthPanel
        title={m.account_email_confirm_done_title()}
        intro={m.account_email_confirm_done_intro()}
      >
        <Button render={<Link to="/account" />} variant="primary" size="lg" isFullWidth>
          {m.account_email_confirm_done_button()}
        </Button>
      </AuthPanel>
    );
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    confirm.mutate();
  }

  return (
    <AuthPanel title={m.account_email_confirm_title()} intro={m.account_email_confirm_intro()}>
      <form onSubmit={submit}>
        <Button type="submit" variant="primary" size="lg" isFullWidth isPending={confirm.isPending}>
          {m.account_email_confirm_button()}
        </Button>
        {confirm.isError ? (
          <p className="mt-3 text-sm text-danger">{describeError(confirm.error)}</p>
        ) : null}
      </form>
    </AuthPanel>
  );
}
