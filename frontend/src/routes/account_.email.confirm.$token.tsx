import type { FormEvent } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useMutation } from '@tanstack/react-query'
import { Button } from '@/components/primitive'
import { AuthPanel, DeadLinkPanel } from '@/components/platform'
import { ApiError, confirmEmailChange, describeError } from '@/lib/api'
import { forgetLinkToken } from '@/lib/guard'
import { m } from '@/paraglide/messages'

/**
 * Where the email-change link lands (D05): it confirms and returns to the
 * account page, signed in or not, which is why it is a public path (`__root.tsx`)
 * like every other single-use link rather than a route the session guard covers.
 * Confirming is an explicit action, never fired on page load, so opening the
 * link (a mail scanner, a prefetch) never spends it by itself.
 */
export const Route = createFileRoute('/account_/email/confirm/$token')({
  beforeLoad: () => {
    forgetLinkToken('/account/email/confirm')
  },
  component: ConfirmEmailPage,
})

function ConfirmEmailPage() {
  const { token } = Route.useParams()
  const confirm = useMutation({ mutationFn: () => confirmEmailChange(token) })
  const tokenDead =
    confirm.error instanceof ApiError && confirm.error.code === 'email_change_invalid'

  if (tokenDead) {
    return (
      <DeadLinkPanel>
        <Button render={<Link to="/login" />} variant="outline" size="lg" isFullWidth>
          {m.dead_link_button()}
        </Button>
      </DeadLinkPanel>
    )
  }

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
    )
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    confirm.mutate()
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
  )
}
