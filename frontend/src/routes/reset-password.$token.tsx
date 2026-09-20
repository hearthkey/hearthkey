import { useState, type FormEvent } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useMutation } from '@tanstack/react-query'
import { Button, Field, FieldError, FieldGroup, FieldLabel, Input } from '@/components/primitive'
import { AuthPanel, DeadLinkPanel, PasswordStrengthMeter } from '@/components/platform'
import { ApiError, describeError } from '@/lib/api'
import { resetPassword } from '@/lib/api/invitations'
import { forgetLinkToken } from '@/lib/guard'
import { m } from '@/paraglide/messages'

export const Route = createFileRoute('/reset-password/$token')({
  // There is no GET to check the token against first (§3): it is only
  // validated when the new password is submitted.
  beforeLoad: () => {
    forgetLinkToken('/reset-password')
  },
  component: ResetPasswordPage,
})

function ResetPasswordPage() {
  const { token } = Route.useParams()
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const reset = useMutation({ mutationFn: () => resetPassword(token, password) })
  const mismatch = confirm !== '' && confirm !== password
  const tokenDead = reset.error instanceof ApiError && reset.error.code === 'action_token_invalid'

  if (tokenDead) {
    return (
      <DeadLinkPanel>
        <Button render={<Link to="/login" />} variant="outline" size="lg" isFullWidth>
          {m.dead_link_button()}
        </Button>
      </DeadLinkPanel>
    )
  }

  if (reset.isSuccess) {
    return (
      <AuthPanel title={m.reset_password_done_title()} intro={m.reset_password_done_intro()}>
        <Button render={<Link to="/login" />} variant="primary" size="lg" isFullWidth>
          {m.reset_password_done_button()}
        </Button>
      </AuthPanel>
    )
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    if (mismatch) return
    reset.mutate()
  }

  return (
    <AuthPanel title={m.reset_password_title()} intro={m.reset_password_intro()}>
      <form onSubmit={submit}>
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="password">{m.reset_password_password()}</FieldLabel>
            <Input
              id="password"
              type="password"
              name="password"
              size="lg"
              autoComplete="new-password"
              autoFocus
              required
              minLength={8}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <PasswordStrengthMeter password={password} />
          </Field>
          <Field>
            <FieldLabel htmlFor="confirm">{m.reset_password_confirm()}</FieldLabel>
            <Input
              id="confirm"
              type="password"
              name="confirm"
              size="lg"
              autoComplete="new-password"
              required
              isError={mismatch}
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
            />
          </Field>
          <FieldError>
            {mismatch
              ? m.reset_password_mismatch()
              : reset.isError
                ? describeError(reset.error)
                : null}
          </FieldError>
          <Button
            type="submit"
            variant="primary"
            size="lg"
            isFullWidth
            isPending={reset.isPending}
            isDisabled={mismatch}
          >
            {m.reset_password_submit()}
          </Button>
        </FieldGroup>
      </form>
    </AuthPanel>
  )
}
