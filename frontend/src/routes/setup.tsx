import { useState, type FormEvent } from 'react'
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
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
import { describeError, setup, statusQueryOptions } from '@/lib/api'
import { safeRedirect, restoreSession } from '@/lib/guard'
import { getSession, setSession } from '@/lib/session'

/** Creates the admin account on a fresh server; goes away once one exists. */
export const Route = createFileRoute('/setup')({
  // The key is always returned, as undefined when unsafe: a child's validated
  // search is merged over the parent's raw one, so leaving it out would keep
  // the unsafe value.
  validateSearch: (search: Record<string, unknown>): { redirect?: string } => ({
    redirect: safeRedirect(search.redirect),
  }),
  beforeLoad: async ({ context, search }) => {
    await restoreSession()
    if (getSession()) {
      throw redirect({ to: search.redirect ?? '/secrets', replace: true })
    }
    const status = await context.queryClient.ensureQueryData(statusQueryOptions)
    if (!status.setupRequired) {
      throw redirect({ to: '/login', search, replace: true })
    }
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: SetupPage,
})

function SetupPage() {
  const { redirect } = Route.useSearch()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [email, setEmail] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const create = useMutation({
    mutationFn: setup,
    onSuccess: (session) => {
      setSession(session)
      queryClient.setQueryData(statusQueryOptions.queryKey, (s) =>
        s ? { ...s, setupRequired: false } : s,
      )
      void navigate({ to: redirect ?? '/secrets', replace: true })
    },
  })
  const mismatch = confirm !== '' && confirm !== password

  function submit(e: FormEvent) {
    e.preventDefault()
    if (mismatch) return
    create.mutate({ email, password, displayName })
  }

  return (
    <AuthPanel
      title="Create the admin account"
      intro="This server has no users yet. The first account is the administrator; there is no second role in this release."
    >
      <form onSubmit={submit}>
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="email">Email</FieldLabel>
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
            <FieldLabel htmlFor="name" hint="optional">
              Name
            </FieldLabel>
            <Input
              id="name"
              type="text"
              name="name"
              size="lg"
              autoComplete="name"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="password" hint="at least 8 characters">
              Password
            </FieldLabel>
            <Input
              id="password"
              type="password"
              name="password"
              size="lg"
              autoComplete="new-password"
              required
              minLength={8}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="confirm">Confirm password</FieldLabel>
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
              ? 'The passwords do not match.'
              : create.isError
                ? describeError(create.error)
                : null}
          </FieldError>
          <Button
            type="submit"
            variant="primary"
            size="lg"
            isFullWidth
            isPending={create.isPending}
            isDisabled={mismatch}
          >
            Create account and sign in
          </Button>
        </FieldGroup>
      </form>
    </AuthPanel>
  )
}
