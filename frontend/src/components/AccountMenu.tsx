import { useState, type FormEvent } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useMutation, useQuery } from '@tanstack/react-query'
import { changePassword, describeError, logout, statusQueryOptions } from '@/lib/api'
import { forgetSession } from '@/lib/guard'
import { userLabel, type Session } from '@/lib/session'
import { ConfirmDialog, Dialog } from './Dialog'
import { Menu, MenuItem, MenuRule } from './Menu'
import { StatusCard } from './StatusCard'
import { Button, Field, Notice, Problem } from './ui'

type Open = null | 'password' | 'status' | 'everywhere'

/** The account menu: password, server status and the two ways out. */
export function AccountMenu({ session }: { session: Session }) {
  const [open, setOpen] = useState<Open>(null)
  const navigate = useNavigate()

  async function signOut(everywhere: boolean) {
    try {
      await logout(everywhere)
    } catch {
      // The token may already be gone; forgetting it locally is what matters.
    }
    forgetSession()
    void navigate({ to: '/login', search: {} })
  }

  const everywhere = useMutation({ mutationFn: () => signOut(true) })

  return (
    <>
      <Menu
        trigger={<Avatar name={userLabel(session.user)} />}
        label={`Account: ${userLabel(session.user)}`}
      >
        <div className="px-3 py-1.5 text-xs text-stone-500">
          <div className="truncate font-medium text-stone-800 dark:text-stone-200">
            {userLabel(session.user)}
          </div>
          <div className="truncate">{session.user.email}</div>
        </div>
        <MenuRule />
        <MenuItem onSelect={() => setOpen('password')}>Change password…</MenuItem>
        <MenuItem onSelect={() => setOpen('status')}>Server status…</MenuItem>
        <MenuRule />
        <MenuItem onSelect={() => setOpen('everywhere')}>Sign out everywhere…</MenuItem>
        <MenuItem onSelect={() => void signOut(false)}>Sign out</MenuItem>
      </Menu>

      <PasswordDialog open={open === 'password'} onClose={() => setOpen(null)} />
      <StatusDialog open={open === 'status'} onClose={() => setOpen(null)} />
      <ConfirmDialog
        open={open === 'everywhere'}
        onClose={() => setOpen(null)}
        onConfirm={() => everywhere.mutate()}
        title="Sign out everywhere?"
        confirmLabel="Sign out everywhere"
        pending={everywhere.isPending}
        error={everywhere.error}
      >
        <p>
          Every browser and terminal signed in as {userLabel(session.user)} is signed out, this one
          included. Machine identities are not affected.
        </p>
      </ConfirmDialog>
    </>
  )
}

/** Initials in an ember disc: the account, at a glance. */
function Avatar({ name }: { name: string }) {
  const initials = name
    .split(/[\s@._-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]!.toUpperCase())
    .join('')
  return (
    <span className="inline-flex size-8 items-center justify-center rounded-full bg-ember-600 text-xs font-semibold text-white hover:bg-ember-700">
      {initials || '?'}
    </span>
  )
}

function PasswordDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const change = useMutation({
    mutationFn: changePassword,
    onSuccess: () => {
      setCurrent('')
      setNext('')
      setConfirm('')
    },
  })
  const mismatch = confirm !== '' && confirm !== next

  function close() {
    change.reset()
    onClose()
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    if (mismatch) return
    change.mutate({ currentPassword: current, newPassword: next })
  }

  return (
    <Dialog open={open} onClose={close} title="Change password">
      {change.isSuccess ? (
        <div className="space-y-4">
          <Notice>Password changed. Your other sessions have been signed out.</Notice>
          <div className="flex justify-end">
            <Button onClick={close}>Done</Button>
          </div>
        </div>
      ) : (
        <form onSubmit={submit} className="space-y-4">
          <Field
            label="Current password"
            type="password"
            autoComplete="current-password"
            required
            autoFocus
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
          />
          <Field
            label="New password"
            hint="at least 8 characters"
            type="password"
            autoComplete="new-password"
            required
            minLength={8}
            value={next}
            onChange={(e) => setNext(e.target.value)}
          />
          <Field
            label="Confirm new password"
            type="password"
            autoComplete="new-password"
            required
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
          />
          <Problem>
            {mismatch
              ? 'The passwords do not match.'
              : change.isError
                ? describeError(change.error) === 'That email and password do not match.'
                  ? 'The current password is incorrect.'
                  : describeError(change.error)
                : null}
          </Problem>
          <p className="text-sm text-stone-500">
            Changing it signs out your other sessions; this one stays.
          </p>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={close} disabled={change.isPending}>
              Cancel
            </Button>
            <Button type="submit" disabled={change.isPending || mismatch}>
              {change.isPending ? 'Changing…' : 'Change password'}
            </Button>
          </div>
        </form>
      )}
    </Dialog>
  )
}

function StatusDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const status = useQuery({ ...statusQueryOptions, enabled: open })
  return (
    <Dialog open={open} onClose={onClose} title="Server status">
      {status.data ? (
        <StatusCard status={status.data} />
      ) : status.error ? (
        <Problem>{describeError(status.error)}</Problem>
      ) : (
        <p className="text-sm text-stone-500">Contacting server…</p>
      )}
      <div className="mt-4 flex justify-end">
        <Button variant="secondary" onClick={onClose}>
          Close
        </Button>
      </div>
    </Dialog>
  )
}
