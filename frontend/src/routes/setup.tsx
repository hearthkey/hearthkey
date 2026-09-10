import { useState, type FormEvent } from 'react'
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AuthPanel, Button, Field, Problem } from '@/components/ui'
import { describeError, setup, statusQueryOptions } from '@/lib/api'
import { safeRedirect, verifyStoredSession } from '@/lib/guard'
import { getSession, setSession } from '@/lib/session'

/** Creates the admin account on a fresh server; goes away once one exists. */
export const Route = createFileRoute('/setup')({
  validateSearch: (search: Record<string, unknown>): { redirect?: string } => {
    const redirect = safeRedirect(search.redirect)
    return redirect ? { redirect } : {}
  },
  beforeLoad: async ({ context, search }) => {
    await verifyStoredSession()
    if (getSession()) {
      throw redirect({ to: search.redirect ?? '/secrets', replace: true })
    }
    const status = await context.queryClient.ensureQueryData(statusQueryOptions)
    if (!status.setupRequired) {
      throw redirect({ to: '/login', search, replace: true })
    }
  },
  pendingComponent: () => <p className="text-stone-500">Contacting server…</p>,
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
      <form onSubmit={submit} className="space-y-5">
        <Field
          label="Email"
          type="email"
          name="email"
          autoComplete="username"
          autoFocus
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <Field
          label="Name"
          hint="optional"
          type="text"
          name="name"
          autoComplete="name"
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
        />
        <Field
          label="Password"
          hint="at least 8 characters"
          type="password"
          name="password"
          autoComplete="new-password"
          required
          minLength={8}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <Field
          label="Confirm password"
          type="password"
          name="confirm"
          autoComplete="new-password"
          required
          value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
        />
        <Problem>
          {mismatch
            ? 'The passwords do not match.'
            : create.isError
              ? describeError(create.error)
              : null}
        </Problem>
        <Button type="submit" disabled={create.isPending || mismatch} className="w-full">
          {create.isPending ? 'Creating…' : 'Create account and sign in'}
        </Button>
      </form>
    </AuthPanel>
  )
}
