import { useState, type FormEvent } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useMutation, useQuery } from '@tanstack/react-query'
import { CheckIcon, KeyRoundIcon, LogOutIcon, ServerIcon, ShieldOffIcon } from 'lucide-react'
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
  DropdownMenuGroup,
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
import { ApiError, changePassword, describeError, logout, statusQueryOptions } from '@/lib/api'
import { forgetSession } from '@/lib/guard'
import { userLabel, type Session } from '@/lib/session'
import { m } from '@/paraglide/messages'
import { getLocale, locales, setLocale, type Locale } from '@/paraglide/runtime'
import { StatusCard } from '../StatusCard'

/**
 * Every shipped locale under its own name, so someone who reads only that
 * language can find it. en-XA is the generated pseudolocale for layout checks
 * and never reaches a production build's picker.
 */
const localeNames: Record<Locale, string> = {
  en: 'English',
  'en-XA': 'Pseudolocale',
}

const pickableLocales = locales.filter((l) => l !== 'en-XA' || !import.meta.env.PROD)

type Open = null | 'password' | 'status' | 'everywhere' | 'retry'

/** The account menu: password, server status and the two ways out. */
export function AccountMenu({ session }: { session: Session }) {
  const [open, setOpen] = useState<Open>(null)
  const navigate = useNavigate()

  /**
   * The server clears the cookie only when it has revoked the session, so a
   * failed request leaves this device signed in and the caller says so; the
   * signed-out screen would otherwise promise something that did not happen.
   * A 401 means the session is already gone and only the memory of it remains.
   */
  async function signOut(everywhere: boolean) {
    try {
      await logout(everywhere)
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 401)) throw e
    }
    forgetSession()
    await navigate({ to: '/login', search: {} })
  }

  const everywhere = useMutation({ mutationFn: () => signOut(true) })
  const here = useMutation({ mutationFn: () => signOut(false), onError: () => setOpen('retry') })
  const name = userLabel(session.user)

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={m.account_menu_label({ name })}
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
          <DropdownMenuItem onClick={() => setOpen('password')}>
            <KeyRoundIcon />
            {m.account_change_password()}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => setOpen('status')}>
            <ServerIcon />
            {m.account_server_status()}
          </DropdownMenuItem>
          <LanguageMenu />
          <DropdownMenuSeparator />
          <DropdownMenuItem onClick={() => setOpen('everywhere')}>
            <ShieldOffIcon />
            {m.account_sign_out_everywhere()}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => here.mutate()}>
            <LogOutIcon />
            {m.account_sign_out()}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <PasswordDialog isOpen={open === 'password'} onClose={() => setOpen(null)} />
      <StatusDialog isOpen={open === 'status'} onClose={() => setOpen(null)} />
      <ConfirmDialog
        isOpen={open === 'everywhere'}
        onOpenChange={(o) => !o && setOpen(null)}
        onConfirm={() => everywhere.mutate()}
        title={m.account_sign_out_everywhere_title()}
        description={m.account_sign_out_everywhere_description({ name })}
        confirmLabel={m.account_sign_out_everywhere_confirm()}
        isPending={everywhere.isPending}
        error={everywhere.error}
      />
      <ConfirmDialog
        isOpen={open === 'retry'}
        onOpenChange={(o) => {
          if (o) return
          here.reset()
          setOpen(null)
        }}
        onConfirm={() => here.mutate()}
        title={m.account_sign_out_failed_title()}
        description={m.account_sign_out_failed_description()}
        confirmLabel={m.account_sign_out_retry()}
        variant="primary"
        isPending={here.isPending}
        error={here.error}
      />
    </>
  )
}

/**
 * The language picker. `setLocale` saves the choice under hearthkey.locale and
 * reloads the document, which is the right behaviour for a settings change: no
 * component has to subscribe to the locale, and the session restores itself on
 * load exactly as it does on any other page view.
 */
function LanguageMenu() {
  const current = getLocale()
  if (pickableLocales.length < 2) return null
  return (
    <>
      <DropdownMenuSeparator />
      <DropdownMenuLabel>{m.account_language()}</DropdownMenuLabel>
      <DropdownMenuGroup>
        {pickableLocales.map((locale) => (
          <DropdownMenuItem
            key={locale}
            role="menuitemradio"
            aria-checked={locale === current}
            onClick={() => void setLocale(locale)}
          >
            {locale === current ? <CheckIcon /> : <span className="size-4" />}
            {localeNames[locale]}
          </DropdownMenuItem>
        ))}
      </DropdownMenuGroup>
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

  // The dialog outlives a close, so the typed passwords are dropped here
  // rather than left in the fields for whoever opens it next.
  function close() {
    setCurrent('')
    setNext('')
    setConfirm('')
    change.reset()
    onClose()
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    if (mismatch) return
    change.mutate({ currentPassword: current, newPassword: next })
  }

  // The server tells a wrong current password apart from a wrong sign-in with
  // its own code now, so the catalogue words it and nothing compares sentences.
  const problem = mismatch
    ? m.account_password_mismatch()
    : change.isError
      ? describeError(change.error)
      : null

  return (
    <Dialog open={isOpen} onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.account_password_title()}</DialogTitle>
          <DialogDescription>{m.account_password_description()}</DialogDescription>
        </DialogHeader>
        {change.isSuccess ? (
          <>
            <FieldNotice>{m.account_password_changed()}</FieldNotice>
            <DialogFooter>
              <Button variant="primary" onClick={close}>
                {m.account_done()}
              </Button>
            </DialogFooter>
          </>
        ) : (
          <form onSubmit={submit} className="contents">
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="pw-current">{m.account_current_password()}</FieldLabel>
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
                <FieldLabel htmlFor="pw-next" hint={m.account_new_password_hint()}>
                  {m.account_new_password()}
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
                <FieldLabel htmlFor="pw-confirm">{m.account_confirm_password()}</FieldLabel>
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
                {m.common_cancel()}
              </Button>
              <Button
                type="submit"
                variant="primary"
                isPending={change.isPending}
                isDisabled={mismatch}
              >
                {m.account_password_submit()}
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
          <DialogTitle>{m.account_status_title()}</DialogTitle>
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
            {m.common_close()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
