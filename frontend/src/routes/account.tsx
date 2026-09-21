import { useMemo, useRef, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { ClockIcon, MonitorIcon, TerminalIcon, UsersRoundIcon } from 'lucide-react'
import {
  Avatar,
  Badge,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldNotice,
  Input,
  Spinner,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableRow,
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/primitive'
import { AccountCard, ConfirmDialog, PhotoCropper, ProjectChip } from '@/components/platform'
import {
  accountKey,
  accountQueryOptions,
  accountSessionsKey,
  accountSessionsQueryOptions,
  cancelEmailChange,
  changeEmail,
  changePassword,
  deleteAccountPhoto,
  denyCliLogin,
  describeCode,
  describeError,
  revokeOtherSessions,
  revokeSession,
  statusQueryOptions,
  updateAccount,
  uploadAccountPhoto,
  type Account,
  type AccountSession,
  type ServerStatus,
} from '@/lib/api'
import { cn } from '@/lib/cn'
import { requireSession } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'
import { fullTime, timeAgo } from '@/lib/format'
import { photoAccept, photoFileProblem } from '@/lib/photo'
import { Rich } from '@/lib/i18n'
import { localeNames, pickableLocales } from '@/lib/locale'
import { isBuiltInRole, roleName } from '@/lib/roles'
import { getSession, setSession, useSession, userLabel, type SessionUser } from '@/lib/session'
import { parseUserAgent } from '@/lib/userAgent'
import { m } from '@/paraglide/messages'
import { getLocale, setLocale, type Locale } from '@/paraglide/runtime'

export const Route = createFileRoute('/account')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(accountQueryOptions),
      context.queryClient.ensureQueryData(accountSessionsQueryOptions),
    ]),
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ({ error }) => <FieldError>{describeError(error)}</FieldError>,
  component: AccountPage,
})

const crumbs: Crumb[] = [{ label: m.account_page_title() }]

/** Every card gets a message pair; the label is what the mock (M5.2) calls
 * this in-page anchor, kept plain text since it points nowhere but down. */
const sections = [
  { id: 'profile', label: m.account_page_nav_profile },
  { id: 'sign-in', label: m.account_page_nav_sign_in },
  { id: 'security', label: m.account_page_nav_security },
  { id: 'sessions', label: m.account_page_nav_sessions },
  { id: 'preferences', label: m.account_page_nav_preferences },
  { id: 'access', label: m.account_page_nav_access },
] as const

/**
 * `/account`: the six sections of D05 on one page, each saving on its own
 * (M5.2). The left column is in-page anchors, not navigation, so it is a
 * plain list of `<a href="#…">`, not the router's `Link`.
 */
function AccountPage() {
  useHeader(crumbs)
  const { data: account } = useSuspenseQuery(accountQueryOptions)
  const status = useQuery(statusQueryOptions)
  // `mailConfigured` is added to `GET /status` by TB-00/D05; not yet part of
  // `ServerStatus` (status.ts, not edited here), so it is read defensively.
  const mailConfigured =
    (status.data as (ServerStatus & { mailConfigured?: boolean }) | undefined)?.mailConfigured ??
    true

  return (
    <div className="grid gap-6 lg:grid-cols-[13rem_1fr]">
      <nav aria-label={m.account_page_title()} className="h-fit space-y-0.5 lg:sticky lg:top-4">
        {sections.map((s) => (
          <a
            key={s.id}
            href={`#${s.id}`}
            className="block rounded-md px-2.5 py-1.5 text-sm text-label hover:bg-foreground/5 hover:text-foreground"
          >
            {s.label()}
          </a>
        ))}
      </nav>
      <div className="min-w-0 space-y-6">
        <ProfileCard account={account} />
        <SignInCard account={account} mailConfigured={mailConfigured} />
        <SecurityCard account={account} />
        <SessionsCard />
        <PreferencesCard account={account} />
        <AccessCard account={account} />
      </div>
    </div>
  )
}

/** Applies a patch to the app-wide session store, so the shell's top bar
 * shows a new name or photo without waiting for its own next fetch. */
function patchSessionUser(patch: Partial<SessionUser>) {
  const current = getSession()
  if (current) setSession({ ...current, user: { ...current.user, ...patch } })
}

function ProfileCard({ account }: { account: Account }) {
  const queryClient = useQueryClient()
  const [firstName, setFirstName] = useState(account.user.firstName)
  const [lastName, setLastName] = useState(account.user.lastName)
  const [displayName, setDisplayName] = useState(account.user.displayName)
  const fileInput = useRef<HTMLInputElement>(null)
  // The picture waiting in the cropper, and the refusal this browser made on
  // its own (too big, or a type the server does not decode) before anything
  // was sent. A server refusal shows inside the cropper instead (M5.3).
  const [cropping, setCropping] = useState<File | null>(null)
  const [refusedCode, setRefusedCode] = useState<string | null>(null)
  const [isDropTarget, setIsDropTarget] = useState(false)
  const invalidate = () => queryClient.invalidateQueries({ queryKey: accountKey })

  const save = useMutation({
    mutationFn: () => {
      const input: { firstName?: string; lastName?: string; displayName?: string } = {}
      if (firstName.trim() !== account.user.firstName) input.firstName = firstName.trim()
      if (lastName.trim() !== account.user.lastName) input.lastName = lastName.trim()
      if (displayName.trim() !== account.user.displayName) input.displayName = displayName.trim()
      return updateAccount(input)
    },
    onSuccess: async (updated) => {
      patchSessionUser({
        firstName: updated.user.firstName,
        lastName: updated.user.lastName,
        displayName: updated.user.displayName,
      })
      await invalidate()
    },
  })

  const upload = useMutation({
    mutationFn: (photo: Blob) => uploadAccountPhoto(photo),
    onSuccess: async ({ photoUrl }) => {
      patchSessionUser({ photoUrl })
      setCropping(null)
      await invalidate()
    },
  })

  /**
   * A file the person picked or dropped. The size and the type are checked
   * here so a 6 MiB photo never travels; everything else the server decides,
   * and the cropper shows its answer without closing.
   */
  function accept(file: File | undefined) {
    if (!file) return
    upload.reset()
    const problem = photoFileProblem(file)
    setRefusedCode(problem)
    setCropping(problem ? null : file)
  }

  const removePhoto = useMutation({
    mutationFn: deleteAccountPhoto,
    onSuccess: async () => {
      patchSessionUser({ photoUrl: null })
      await invalidate()
    },
  })

  const dirty =
    firstName.trim() !== account.user.firstName ||
    lastName.trim() !== account.user.lastName ||
    displayName.trim() !== account.user.displayName
  const canSave = dirty && firstName.trim() !== '' && lastName.trim() !== ''

  function submit(e: FormEvent) {
    e.preventDefault()
    if (canSave) save.mutate()
  }

  const photoProblem = refusedCode
    ? describeCode(refusedCode)
    : removePhoto.isError
      ? describeError(removePhoto.error)
      : null

  return (
    <AccountCard id="profile" title={m.account_page_profile_title()}>
      <div className="flex flex-wrap items-start gap-4">
        {/* Dropping a file on the picture opens the cropper too (M5.3). The
            buttons beside it are what a keyboard uses, so the drop area needs
            no focus of its own. */}
        <div
          data-slot="account-photo-drop"
          onDragOver={(e) => {
            e.preventDefault()
            setIsDropTarget(true)
          }}
          onDragLeave={() => setIsDropTarget(false)}
          onDrop={(e) => {
            e.preventDefault()
            setIsDropTarget(false)
            accept(e.dataTransfer.files[0])
          }}
          className={cn(
            'rounded-full ring-offset-2 ring-offset-container',
            isDropTarget && 'ring-2 ring-primary',
          )}
        >
          <Avatar name={userLabel(account.user)} photoUrl={account.user.photoUrl} size="lg" />
        </div>
        <div className="min-w-0 flex-1 space-y-2">
          <div className="flex flex-wrap gap-2">
            <Button type="button" size="sm" onClick={() => fileInput.current?.click()}>
              {m.account_page_profile_upload_photo()}
            </Button>
            {account.user.photoUrl ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                isPending={removePhoto.isPending}
                onClick={() => removePhoto.mutate()}
              >
                {m.account_page_profile_remove_photo()}
              </Button>
            ) : null}
            <input
              ref={fileInput}
              type="file"
              accept={photoAccept}
              className="hidden"
              onChange={(e) => {
                const file = e.target.files?.[0]
                e.target.value = ''
                accept(file)
              }}
            />
          </div>
          <p className="text-xs text-accent">{m.account_page_profile_photo_hint()}</p>
          <FieldError>{photoProblem}</FieldError>
        </div>
      </div>
      {cropping ? (
        <PhotoCropper
          // A fresh file is a fresh crop: remounting drops the old window.
          key={`${cropping.name}:${cropping.size}:${cropping.lastModified}`}
          file={cropping}
          isOpen
          onOpenChange={(open) => !open && setCropping(null)}
          isPending={upload.isPending}
          error={upload.isError ? upload.error : undefined}
          onSave={(photo) => upload.mutate(photo)}
          onChooseAnother={() => fileInput.current?.click()}
        />
      ) : null}
      <form onSubmit={submit} className="space-y-5">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field>
            <FieldLabel htmlFor="profile-first-name">
              {m.account_page_profile_first_name()}
            </FieldLabel>
            <Input
              id="profile-first-name"
              autoComplete="given-name"
              required
              value={firstName}
              onChange={(e) => setFirstName(e.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="profile-last-name">
              {m.account_page_profile_last_name()}
            </FieldLabel>
            <Input
              id="profile-last-name"
              autoComplete="family-name"
              required
              value={lastName}
              onChange={(e) => setLastName(e.target.value)}
            />
          </Field>
        </div>
        <Field>
          <FieldLabel
            htmlFor="profile-display-name"
            hint={m.account_page_profile_display_name_optional()}
          >
            {m.account_page_profile_display_name()}
          </FieldLabel>
          <Input
            id="profile-display-name"
            autoComplete="nickname"
            placeholder={`${firstName} ${lastName}`.trim()}
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
          />
          <FieldDescription>{m.account_page_profile_display_name_hint()}</FieldDescription>
        </Field>
        <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
        <div className="flex justify-end">
          <Button type="submit" variant="primary" isPending={save.isPending} isDisabled={!canSave}>
            {m.common_save()}
          </Button>
        </div>
      </form>
    </AccountCard>
  )
}

function SignInCard({ account, mailConfigured }: { account: Account; mailConfigured: boolean }) {
  const queryClient = useQueryClient()
  const [dialog, setDialog] = useState<null | 'email' | 'password'>(null)
  const cancelPending = useMutation({
    mutationFn: cancelEmailChange,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: accountKey }),
  })

  return (
    <AccountCard id="sign-in" title={m.account_page_sign_in_title()}>
      {account.pendingEmail ? (
        <div className="flex flex-wrap items-center gap-3 rounded-md border border-info/20 bg-info/10 p-3 text-sm">
          <p className="min-w-0 flex-1">
            <Rich
              text={m.account_page_pending_email_banner({ email: account.pendingEmail.email })}
              tags={{ email: (s) => <span dir="ltr">{s}</span> }}
            />
          </p>
          <Button
            variant="ghost"
            size="sm"
            isPending={cancelPending.isPending}
            onClick={() => cancelPending.mutate()}
          >
            {m.account_page_cancel_email_change()}
          </Button>
        </div>
      ) : null}
      <FieldError>{cancelPending.isError ? describeError(cancelPending.error) : null}</FieldError>

      <div className="flex flex-wrap items-center gap-3 border-t border-border pt-4 first:border-t-0 first:pt-0">
        <div className="min-w-0 flex-1">
          <div className="text-sm font-medium text-label">{m.account_page_email_label()}</div>
          <div dir="ltr" className="truncate">
            {account.user.email}
          </div>
        </div>
        {mailConfigured ? (
          <Button variant="outline" size="sm" onClick={() => setDialog('email')}>
            {m.account_page_email_change()}
          </Button>
        ) : (
          <p className="max-w-48 text-xs text-accent">{m.account_page_email_readonly_hint()}</p>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-3 border-t border-border pt-4">
        <div className="min-w-0 flex-1">
          <div className="text-sm font-medium text-label">{m.account_page_password_label()}</div>
          <div className="text-sm text-accent">
            {m.account_page_password_last_changed({ when: timeAgo(account.passwordChangedAt) })}
          </div>
        </div>
        <Button variant="outline" size="sm" onClick={() => setDialog('password')}>
          {m.account_page_password_change()}
        </Button>
      </div>

      <EmailDialog isOpen={dialog === 'email'} onClose={() => setDialog(null)} />
      <PasswordDialog isOpen={dialog === 'password'} onClose={() => setDialog(null)} />
    </AccountCard>
  )
}

function EmailDialog({ isOpen, onClose }: { isOpen: boolean; onClose: () => void }) {
  const queryClient = useQueryClient()
  const [newEmail, setNewEmail] = useState('')
  const [currentPassword, setCurrentPassword] = useState('')

  function close() {
    setNewEmail('')
    setCurrentPassword('')
    change.reset()
    onClose()
  }

  const change = useMutation({
    mutationFn: () => changeEmail({ newEmail, currentPassword }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: accountKey })
      close()
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    change.mutate()
  }

  return (
    <Dialog open={isOpen} onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.account_page_email_dialog_title()}</DialogTitle>
          <DialogDescription>{m.account_page_email_dialog_description()}</DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="contents">
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="account-new-email">
                {m.account_page_email_dialog_new_email()}
              </FieldLabel>
              <Input
                id="account-new-email"
                type="email"
                dir="ltr"
                autoComplete="email"
                required
                autoFocus
                value={newEmail}
                onChange={(e) => setNewEmail(e.target.value)}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="account-email-current-password">
                {m.account_page_email_dialog_current_password()}
              </FieldLabel>
              <Input
                id="account-email-current-password"
                type="password"
                autoComplete="current-password"
                required
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
              />
            </Field>
            <FieldError>{change.isError ? describeError(change.error) : null}</FieldError>
          </FieldGroup>
          <DialogFooter>
            <Button variant="ghost" onClick={close} isDisabled={change.isPending}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" variant="primary" isPending={change.isPending}>
              {m.account_page_email_dialog_submit()}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/**
 * Password change, moved here from the account menu's dialog (D05): same
 * behaviour, its fields dropped on every close.
 */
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

  const problem = mismatch
    ? m.account_page_password_dialog_mismatch()
    : change.isError
      ? describeError(change.error)
      : null

  return (
    <Dialog open={isOpen} onOpenChange={(o) => !o && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.account_page_password_dialog_title()}</DialogTitle>
          <DialogDescription>{m.account_page_password_dialog_description()}</DialogDescription>
        </DialogHeader>
        {change.isSuccess ? (
          <>
            <FieldNotice>{m.account_page_password_dialog_changed()}</FieldNotice>
            <DialogFooter>
              <Button variant="primary" onClick={close}>
                {m.account_page_password_dialog_done()}
              </Button>
            </DialogFooter>
          </>
        ) : (
          <form onSubmit={submit} className="contents">
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="account-pw-current">
                  {m.account_page_password_dialog_current()}
                </FieldLabel>
                <Input
                  id="account-pw-current"
                  type="password"
                  autoComplete="current-password"
                  required
                  autoFocus
                  value={current}
                  onChange={(e) => setCurrent(e.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel
                  htmlFor="account-pw-next"
                  hint={m.account_page_password_dialog_new_hint()}
                >
                  {m.account_page_password_dialog_new()}
                </FieldLabel>
                <Input
                  id="account-pw-next"
                  type="password"
                  autoComplete="new-password"
                  required
                  minLength={8}
                  value={next}
                  onChange={(e) => setNext(e.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="account-pw-confirm">
                  {m.account_page_password_dialog_confirm()}
                </FieldLabel>
                <Input
                  id="account-pw-confirm"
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
                {m.account_page_password_dialog_submit()}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

/** A placeholder until TF-12 builds the authenticator, passkeys and recovery
 * codes rows (D06); only the badge is real, from the same `mfa` summary the
 * account menu reads. */
function SecurityCard({ account }: { account: Account }) {
  const twoStepOn = account.user.mfa.totp || account.user.mfa.passkeys > 0
  return (
    <AccountCard
      id="security"
      title={m.account_page_security_title()}
      badge={twoStepOn ? <Badge variant="success">{m.account_two_step_badge()}</Badge> : null}
    >
      <p className="text-sm text-accent">{m.account_page_security_coming_soon()}</p>
    </AccountCard>
  )
}

function authMethodLabel(method: string): string {
  switch (method) {
    case 'pwd':
      return m.account_page_auth_method_pwd()
    case 'otp':
      return m.account_page_auth_method_otp()
    case 'passkey':
      return m.account_page_auth_method_passkey()
    case 'recovery':
      return m.account_page_auth_method_recovery()
    default:
      return method
  }
}

function SessionsCard() {
  const queryClient = useQueryClient()
  const { data: allSessions } = useSuspenseQuery(accountSessionsQueryOptions)
  // Pending CLI logins are rows in the same list (P2 §4), not a route of
  // their own; split them out for the two different row shapes and actions.
  const sessions = allSessions.filter((s) => !s.pending)
  const pending = allSessions.filter((s) => s.pending)
  const [confirmEverywhere, setConfirmEverywhere] = useState(false)
  const session = useSession()
  const name = session ? userLabel(session.user) : ''

  const invalidateSessions = () => queryClient.invalidateQueries({ queryKey: accountSessionsKey })

  const revokeOne = useMutation({
    mutationFn: (id: string) => revokeSession(id),
    onSuccess: invalidateSessions,
  })
  const revokeOthers = useMutation({
    mutationFn: revokeOtherSessions,
    onSuccess: async () => {
      setConfirmEverywhere(false)
      await invalidateSessions()
    },
  })
  const deny = useMutation({
    mutationFn: (id: string) => denyCliLogin(id),
    onSuccess: invalidateSessions,
  })

  const problem = revokeOne.isError
    ? describeError(revokeOne.error)
    : revokeOthers.isError
      ? describeError(revokeOthers.error)
      : deny.isError
        ? describeError(deny.error)
        : null

  return (
    <AccountCard
      id="sessions"
      title={m.account_page_sessions_title()}
      padded={false}
      actions={
        sessions.length > 1 ? (
          <Button variant="outline" size="sm" onClick={() => setConfirmEverywhere(true)}>
            {m.account_page_sign_out_everywhere_else()}
          </Button>
        ) : null
      }
    >
      <Table containerClassName="rounded-none border-0 bg-transparent">
        <TableBody>
          {allSessions.length === 0 ? (
            <TableEmpty colSpan={4}>{m.account_page_access_no_projects()}</TableEmpty>
          ) : (
            <>
              {sessions.map((s) => (
                <SessionRow
                  key={s.id}
                  session={s}
                  isRevoking={revokeOne.isPending && revokeOne.variables === s.id}
                  onRevoke={() => revokeOne.mutate(s.id)}
                />
              ))}
              {pending.map((r) => (
                <PendingCliLoginRow
                  key={r.id}
                  login={r}
                  isDenying={deny.isPending && deny.variables === r.id}
                  onDeny={() => deny.mutate(r.id)}
                />
              ))}
            </>
          )}
        </TableBody>
      </Table>
      <FieldError className="px-4 py-3">{problem}</FieldError>
      <ConfirmDialog
        isOpen={confirmEverywhere}
        onOpenChange={setConfirmEverywhere}
        onConfirm={() => revokeOthers.mutate()}
        title={m.account_page_sign_out_everywhere_confirm_title()}
        description={
          <Rich
            text={m.account_page_sign_out_everywhere_confirm_description({ name })}
            tags={{ name: (s) => s }}
          />
        }
        confirmLabel={m.account_page_sign_out_everywhere_else()}
        isPending={revokeOthers.isPending}
        error={revokeOthers.error}
      />
    </AccountCard>
  )
}

function SessionRow({
  session,
  onRevoke,
  isRevoking,
}: {
  session: AccountSession
  onRevoke: () => void
  isRevoking: boolean
}) {
  const { browser, os } = parseUserAgent(session.userAgent)
  const title =
    session.kind === 'cli'
      ? m.account_page_session_cli()
      : m.account_page_session_browser_on_os({
          browser: browser ?? m.account_page_session_unknown_browser(),
          os: os ?? m.account_page_session_unknown_os(),
        })
  const Icon = session.kind === 'cli' ? TerminalIcon : MonitorIcon
  const methods = session.authMethods.map(authMethodLabel).join(', ')

  return (
    <TableRow>
      <TableCell className="w-8">
        <Icon className="size-4 text-accent" />
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap items-center gap-2">
          <Tooltip>
            <TooltipTrigger render={<span className="cursor-default font-medium" />}>
              {title}
            </TooltipTrigger>
            <TooltipContent dir="ltr">{session.userAgent}</TooltipContent>
          </Tooltip>
          {session.kind === 'cli' && session.label ? (
            <code dir="ltr" className="text-xs text-label">
              {session.label}
            </code>
          ) : null}
          {session.current ? (
            <Badge variant="success">{m.account_page_sessions_current_badge()}</Badge>
          ) : null}
        </div>
        <div className="text-xs text-accent">
          {methods ? `${methods} · ` : ''}
          <span dir="ltr">{session.createdFrom}</span>
        </div>
      </TableCell>
      <TableCell variant="numeric" className="whitespace-nowrap text-xs text-accent">
        {session.lastUsedAt ? (
          <time dateTime={session.lastUsedAt} title={fullTime(session.lastUsedAt)}>
            {timeAgo(session.lastUsedAt)}
          </time>
        ) : null}
      </TableCell>
      <TableCell variant="action">
        {session.current ? null : (
          <Button variant="ghost" size="sm" isPending={isRevoking} onClick={onRevoke}>
            {m.account_sign_out()}
          </Button>
        )}
      </TableCell>
    </TableRow>
  )
}

function PendingCliLoginRow({
  login,
  onDeny,
  isDenying,
}: {
  login: AccountSession
  onDeny: () => void
  isDenying: boolean
}) {
  return (
    <TableRow>
      <TableCell className="w-8">
        <TerminalIcon className="size-4 text-accent" />
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium">{m.account_page_session_cli()}</span>
          {login.label ? (
            <code dir="ltr" className="text-xs text-label">
              {login.label}
            </code>
          ) : null}
          <Badge variant="warning">{m.account_page_cli_pending_badge()}</Badge>
        </div>
        <div className="text-xs text-accent" dir="ltr">
          {login.createdFrom}
        </div>
      </TableCell>
      <TableCell variant="numeric" className="whitespace-nowrap text-xs text-accent">
        <time dateTime={login.createdAt}>{timeAgo(login.createdAt)}</time>
      </TableCell>
      <TableCell variant="action">
        <Button variant="ghost" size="sm" isPending={isDenying} onClick={onDeny}>
          {m.cli_login_deny()}
        </Button>
      </TableCell>
    </TableRow>
  )
}

function PreferencesCard({ account }: { account: Account }) {
  const queryClient = useQueryClient()
  const current = useMemo(() => {
    const fromServer = account.locale
    return fromServer && (pickableLocales as readonly string[]).includes(fromServer)
      ? (fromServer as Locale)
      : getLocale()
  }, [account.locale])

  const change = useMutation({
    mutationFn: (locale: Locale) => updateAccount({ locale }),
    onSuccess: async (_, locale) => {
      await queryClient.invalidateQueries({ queryKey: accountKey })
      void setLocale(locale)
    },
  })

  return (
    <AccountCard id="preferences" title={m.account_page_preferences_title()}>
      <Field className="max-w-xs">
        <FieldLabel htmlFor="account-locale">{m.account_page_language_label()}</FieldLabel>
        <select
          id="account-locale"
          className="h-9 w-full rounded-md border border-border bg-container px-2.5 text-sm text-foreground outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/30"
          value={current}
          disabled={change.isPending}
          onChange={(e) => change.mutate(e.target.value as Locale)}
        >
          {pickableLocales.map((locale) => (
            <option key={locale} value={locale}>
              {localeNames[locale]}
            </option>
          ))}
        </select>
        <FieldDescription>{m.account_page_language_hint()}</FieldDescription>
        <FieldError>{change.isError ? describeError(change.error) : null}</FieldError>
      </Field>
    </AccountCard>
  )
}

function shortTime(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime())
    ? ''
    : d.toLocaleTimeString(getLocale(), {
        hour: '2-digit',
        minute: '2-digit',
      })
}

function AccessCard({ account }: { account: Account }) {
  const session = useSession()
  const reached = useMemo(
    () => new Set(account.projects.flatMap((p) => p.viaGroups)),
    [account.projects],
  )
  const soloGroups = account.groups.filter((g) => !reached.has(g.slug))
  const empty = account.projects.length === 0 && soloGroups.length === 0

  return (
    <AccountCard
      id="access"
      title={m.account_page_access_title()}
      padded={false}
      badge={
        session?.user.instanceRole === 'admin' ? (
          <Badge>{m.account_page_access_instance_admin_badge()}</Badge>
        ) : null
      }
    >
      <Table containerClassName="rounded-none border-0 bg-transparent">
        <TableBody>
          {empty ? (
            <TableEmpty colSpan={3}>{m.account_page_access_no_projects()}</TableEmpty>
          ) : (
            <>
              {account.projects.map((p) => (
                <TableRow key={p.id}>
                  <TableCell>
                    <span className="inline-flex items-center gap-2">
                      <ProjectChip slug={p.slug} />
                      <bdi>{p.name}</bdi>
                    </span>
                  </TableCell>
                  <TableCell>
                    <span className="flex flex-wrap gap-1">
                      {p.roles.map((r) => (
                        <span key={r.role} className="inline-flex flex-wrap gap-1">
                          <Badge>
                            {isBuiltInRole(r.role) ? (
                              roleName(r.role)
                            ) : (
                              <bdi dir="ltr">{r.role}</bdi>
                            )}
                          </Badge>
                          {r.temporaryAccessEndTime ? (
                            <Badge variant="warning">
                              <ClockIcon />
                              {m.account_page_access_until({
                                time: shortTime(r.temporaryAccessEndTime),
                              })}
                            </Badge>
                          ) : null}
                        </span>
                      ))}
                    </span>
                  </TableCell>
                  <TableCell className="text-xs text-accent">
                    {p.viaGroups.length
                      ? m.account_page_access_via_groups({ groups: p.viaGroups.join(', ') })
                      : m.account_page_access_direct()}
                  </TableCell>
                </TableRow>
              ))}
              {soloGroups.map((g) => (
                <TableRow key={g.id}>
                  <TableCell>
                    <span className="inline-flex items-center gap-2">
                      <UsersRoundIcon className="size-4 text-accent" />
                      <bdi>{g.name}</bdi>
                    </span>
                  </TableCell>
                  <TableCell className="text-xs text-accent">
                    {m.account_page_access_group_label()}
                  </TableCell>
                  <TableCell className="text-xs text-accent">
                    {m.account_page_access_no_projects()}
                  </TableCell>
                </TableRow>
              ))}
            </>
          )}
        </TableBody>
      </Table>
    </AccountCard>
  )
}
