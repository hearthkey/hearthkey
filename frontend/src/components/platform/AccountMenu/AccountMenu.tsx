import { useState, type FormEvent } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useMutation, useQuery } from '@tanstack/react-query'
import { KeyRoundIcon, LogOutIcon, ServerIcon, ShieldOffIcon } from 'lucide-react'
import {
  Avatar,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldNotice,
  Input,
  Spinner,
} from '@/components/primitive'
import { ConfirmDialog } from '../ConfirmDialog'
import { changePassword, describeError, logout, statusQueryOptions } from '@/lib/api'
import { forgetSession } from '@/lib/guard'
import { userLabel, type Session } from '@/lib/session'
import { StatusCard } from '../StatusCard'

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
  const name = userLabel(session.user)

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={`Account: ${name}`}
          className="rounded-full outline-0 focus-visible:ring-2 focus-visible:ring-ring/50"
        >
          <Avatar name={name} />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-56">
          <DropdownMenuLabel>
            <div className="truncate font-medium text-foreground">{name}</div>
            <div className="truncate">{session.user.email}</div>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => setOpen('password')}>
            <KeyRoundIcon />
            Change password…
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => setOpen('status')}>
            <ServerIcon />
            Server status…
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => setOpen('everywhere')}>
            <ShieldOffIcon />
            Sign out everywhere…
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => void signOut(false)}>
            <LogOutIcon />
            Sign out
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <PasswordDialog isOpen={open === 'password'} onClose={() => setOpen(null)} />
      <StatusDialog isOpen={open === 'status'} onClose={() => setOpen(null)} />
      <ConfirmDialog
        isOpen={open === 'everywhere'}
        onOpenChange={(o) => !o && setOpen(null)}
        onConfirm={() => everywhere.mutate()}
        title="Sign out everywhere?"
        description={`Every browser and terminal signed in as ${name} is signed out, this one included. Machine identities are not affected.`}
        confirmLabel="Sign out everywhere"
        isPending={everywhere.isPending}
        error={everywhere.error}
      />
    </>
  )
}

function PasswordDialog({ isOpen, onClose }: { isOpen: boolean; onClose: () => void }) {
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

  const problem = mismatch
    ? 'The passwords do not match.'
    : change.isError
      ? describeError(change.error) === 'That email and password do not match.'
        ? 'The current password is incorrect.'
        : describeError(change.error)
      : null

  return (
    <Dialog open={isOpen} onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Change password</DialogTitle>
          <DialogDescription>
            Changing it signs out your other sessions; this one stays.
          </DialogDescription>
        </DialogHeader>
        {change.isSuccess ? (
          <>
            <FieldNotice>Password changed. Your other sessions have been signed out.</FieldNotice>
            <DialogFooter>
              <Button variant="primary" onClick={close}>
                Done
              </Button>
            </DialogFooter>
          </>
        ) : (
          <form onSubmit={submit} className="contents">
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="pw-current">Current password</FieldLabel>
                <Input
                  id="pw-current"
                  type="password"
                  autoComplete="current-password"
                  required
                  autoFocus
                  value={current}
                  onChange={(e) => setCurrent(e.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="pw-next" hint="at least 8 characters">
                  New password
                </FieldLabel>
                <Input
                  id="pw-next"
                  type="password"
                  autoComplete="new-password"
                  required
                  minLength={8}
                  value={next}
                  onChange={(e) => setNext(e.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="pw-confirm">Confirm new password</FieldLabel>
                <Input
                  id="pw-confirm"
                  type="password"
                  autoComplete="new-password"
                  required
                  isError={mismatch}
                  value={confirm}
                  onChange={(e) => setConfirm(e.target.value)}
                />
              </Field>
              <FieldError>{problem}</FieldError>
            </FieldGroup>
            <DialogFooter>
              <Button variant="ghost" onClick={close} isDisabled={change.isPending}>
                Cancel
              </Button>
              <Button
                type="submit"
                variant="primary"
                isPending={change.isPending}
                isDisabled={mismatch}
              >
                Change password
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

function StatusDialog({ isOpen, onClose }: { isOpen: boolean; onClose: () => void }) {
  const status = useQuery({ ...statusQueryOptions, enabled: isOpen })
  return (
    <Dialog open={isOpen} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Server status</DialogTitle>
        </DialogHeader>
        {status.data ? (
          <StatusCard status={status.data} />
        ) : status.error ? (
          <FieldError>{describeError(status.error)}</FieldError>
        ) : (
          <Spinner className="text-accent" />
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
