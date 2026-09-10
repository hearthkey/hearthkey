import { useState, type FormEvent } from 'react'
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { useMutation } from '@tanstack/react-query'
import { AuthPanel, Button, Field, Problem } from '@/components/ui'
import { describeError, login, statusQueryOptions } from '@/lib/api'
import { safeRedirect, verifyStoredSession } from '@/lib/guard'
import { getSession, setSession } from '@/lib/session'

export const Route = createFileRoute('/login')({
  validateSearch: (search: Record<string, unknown>): { redirect?: string } => {
    const redirect = safeRedirect(search.redirect)
    return redirect ? { redirect } : {}
  },
  beforeLoad: async ({ context, search }) => {
    await verifyStoredSession()
    if (getSession()) {
      throw redirect({ to: search.redirect ?? '/secrets', replace: true })
    }
    // A fresh server has nobody to sign in; it wants an admin first.
    const status = await context.queryClient.ensureQueryData(statusQueryOptions)
    if (status.setupRequired) {
      throw redirect({ to: '/setup', search, replace: true })
    }
  },
  pendingComponent: () => <p className="text-stone-500">Contacting server…</p>,
  component: LoginPage,
})

function LoginPage() {
  const { redirect } = Route.useSearch()
  const navigate = useNavigate()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const signIn = useMutation({
    mutationFn: login,
    onSuccess: (session) => {
      setSession(session)
      void navigate({ to: redirect ?? '/secrets', replace: true })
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
        <Problem>{signIn.isError ? describeError(signIn.error) : null}</Problem>
        <Button type="submit" disabled={signIn.isPending} className="w-full">
          {signIn.isPending ? 'Signing in…' : 'Sign in'}
        </Button>
      </form>
    </AuthPanel>
  )
}
