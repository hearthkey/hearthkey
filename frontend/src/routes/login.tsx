import { useState, type FormEvent } from 'react'
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { useMutation } from '@tanstack/react-query'
import {
  Button,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  Spinner,
} from '@/components/primitive'
import { AuthPanel } from '@/components/platform'
import { describeError, isSession, login, statusQueryOptions } from '@/lib/api'
import { safeRedirect, restoreSession } from '@/lib/guard'
import { getSession, setSession } from '@/lib/session'
import { m } from '@/paraglide/messages'

export const Route = createFileRoute('/login')({
  // The key is always returned, as undefined when unsafe: a child's validated
  // search is merged over the parent's raw one, so leaving it out would keep
  // the unsafe value.
  validateSearch: (search: Record<string, unknown>): { redirect?: string } => ({
    redirect: safeRedirect(search.redirect),
  }),
  beforeLoad: async ({ context, search }) => {
    await restoreSession()
    if (getSession()) {
      throw redirect({ to: search.redirect ?? '/', replace: true })
    }
    // A fresh server has nobody to sign in; it wants an admin first.
    const status = await context.queryClient.ensureQueryData(statusQueryOptions)
    if (status.setupRequired) {
      throw redirect({ to: '/setup', search, replace: true })
    }
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: LoginPage,
})

function LoginPage() {
  const { redirect } = Route.useSearch()
  const navigate = useNavigate()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const signIn = useMutation({
    mutationFn: login,
    onSuccess: (result) => {
      // The other two shapes are the second step and the required set-up,
      // which the next commit of this task gives this page.
      if (!isSession(result)) return
      setSession(result)
      void navigate({ to: redirect ?? '/', replace: true })
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    signIn.mutate({ email, password })
  }

  return (
    <AuthPanel title={m.login_title()}>
      <form onSubmit={submit}>
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="email">{m.login_email()}</FieldLabel>
            <Input
              id="email"
              type="email"
              name="email"
              size="lg"
              autoComplete="username"
              autoFocus
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="password">{m.login_password()}</FieldLabel>
            <Input
              id="password"
              type="password"
              name="password"
              size="lg"
              autoComplete="current-password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </Field>
          <FieldError>{signIn.isError ? describeError(signIn.error) : null}</FieldError>
          <Button
            type="submit"
            variant="primary"
            size="lg"
            isFullWidth
            isPending={signIn.isPending}
          >
            {m.login_submit()}
          </Button>
        </FieldGroup>
      </form>
    </AuthPanel>
  )
}
