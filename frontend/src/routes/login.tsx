import { useState, type FormEvent } from 'react'
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { useMutation, useSuspenseQuery } from '@tanstack/react-query'
import { AuthPanel, Button, Field, Problem } from '@/components/ui'
import { ApiError, login, setup, statusQueryOptions } from '@/lib/api'
import { safeRedirect, verifyStoredSession } from '@/lib/guard'
import { getSession, setSession } from '@/lib/session'

export const Route = createFileRoute('/login')({
  validateSearch: (search: Record<string, unknown>): { redirect?: string } => {
    const redirect = safeRedirect(search.redirect)
    return redirect ? { redirect } : {}
  },
  beforeLoad: async ({ search }) => {
    await verifyStoredSession()
    if (getSession()) {
      throw redirect({ to: search.redirect ?? '/', replace: true })
    }
  },
  loader: ({ context }) => context.queryClient.ensureQueryData(statusQueryOptions),
  pendingComponent: () => <p className="text-stone-500">Contacting server…</p>,
  component: LoginPage,
})

function LoginPage() {
  const { data: status } = useSuspenseQuery(statusQueryOptions)
  const { redirect } = Route.useSearch()
  const navigate = useNavigate()

  function done() {
    void navigate({ to: redirect ?? '/', replace: true })
  }

  return status.setupRequired ? <SetupForm onDone={done} /> : <SignInForm onDone={done} />
}

function describe(error: unknown): string {
  if (error instanceof ApiError) {
    switch (error.code) {
      case 'invalid_credentials':
        return 'That email and password do not match.'
      case 'rate_limited':
        return 'Too many attempts. Wait a minute and try again.'
      case 'setup_complete':
        return 'The admin account already exists. Sign in instead.'
      default:
        return error.message
    }
  }
  return 'The server could not be reached.'
}

function SignInForm({ onDone }: { onDone: () => void }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const signIn = useMutation({
    mutationFn: login,
    onSuccess: (session) => {
      setSession(session)
      onDone()
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    signIn.mutate({ email, password })
  }

  return (
    <AuthPanel title="Sign in">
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
          label="Password"
          type="password"
          name="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <Problem>{signIn.isError ? describe(signIn.error) : null}</Problem>
        <Button type="submit" disabled={signIn.isPending} className="w-full">
          {signIn.isPending ? 'Signing in…' : 'Sign in'}
        </Button>
      </form>
    </AuthPanel>
  )
}

function SetupForm({ onDone }: { onDone: () => void }) {
  const [email, setEmail] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const create = useMutation({
    mutationFn: setup,
    onSuccess: (session) => {
      setSession(session)
      onDone()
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
              ? describe(create.error)
              : null}
        </Problem>
        <Button type="submit" disabled={create.isPending || mismatch} className="w-full">
          {create.isPending ? 'Creating…' : 'Create account and sign in'}
        </Button>
      </form>
    </AuthPanel>
  )
}
