import { useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import {
  ClockIcon,
  KeyRoundIcon,
  LifeBuoyIcon,
  MonitorIcon,
  MoreVerticalIcon,
  PlusIcon,
  SmartphoneIcon,
  TerminalIcon,
  UsersRoundIcon,
} from 'lucide-react'
import {
  Avatar,
  Badge,
  Button,
  CopyTextButton,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldNotice,
  iconButtonVariants,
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
import {
  AccountCard,
  ConfirmDialog,
  isStepUpCancelled,
  OtpInput,
  PhotoCropper,
  ProjectChip,
  QrCode,
  RecoveryCodesDialog,
  useStepUp,
} from '@/components/platform'
import {
  accountKey,
  accountMfaKey,
  accountMfaQueryOptions,
  accountQueryOptions,
  accountSessionsKey,
  accountSessionsQueryOptions,
  addPasskey,
  cancelEmailChange,
  changeEmail,
  changePassword,
  confirmTotp,
  deleteAccountPhoto,
  denyCliLogin,
  describeCode,
  describeError,
  passkeyRegistrationOptions,
  regenerateRecoveryCodes,
  removePasskey,
  removeTotp,
  renamePasskey,
  revokeOtherSessions,
  revokeSession,
  startTotpSetup,
  statusQueryOptions,
  updateAccount,
  uploadAccountPhoto,
  type Account,
  type AccountSession,
  type Passkey,
  type ServerStatus,
  type TotpSetup,
} from '@/lib/api'
import { cn } from '@/lib/cn'
import { requireSession } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'
import { fullTime, shortDate, timeAgo } from '@/lib/format'
import { photoAccept, photoFileProblem } from '@/lib/photo'
import { Rich } from '@/lib/i18n'
import { localeNames, pickableLocales } from '@/lib/locale'
import { isBuiltInRole, roleName } from '@/lib/roles'
import { getSession, setSession, useSession, userLabel, type SessionUser } from '@/lib/session'
import { parseUserAgent } from '@/lib/userAgent'
import {
  createCredential,
  credentialSynced,
  PasskeyAbandoned,
  suggestedPasskeyName,
  webauthnAvailable,
} from '@/lib/webauthn'
import { m } from '@/paraglide/messages'
import { getLocale, setLocale, type Locale } from '@/paraglide/runtime'

export const Route = createFileRoute('/account')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(accountQueryOptions),
      context.queryClient.ensureQueryData(accountSessionsQueryOptions),
      context.queryClient.ensureQueryData(accountMfaQueryOptions),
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
        <SecurityCard />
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
  const stepUp = useStepUp()
  const [newEmail, setNewEmail] = useState('')
  const [currentPassword, setCurrentPassword] = useState('')

  function close() {
    setNewEmail('')
    setCurrentPassword('')
    change.reset()
    onClose()
  }

  // The current password is asked for here as well, and is a different thing
  // from stepping up: one proves this change, the other proves the session
  // (D06). A server that wants both asks for both, and the dialog obliges.
  const change = useMutation({
    mutationFn: () =>
      stepUp.run(m.account_page_step_up_change_email(), () =>
        changeEmail({ newEmail, currentPassword }),
      ),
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
  const stepUp = useStepUp()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const change = useMutation({
    mutationFn: (input: { currentPassword: string; newPassword: string }) =>
      stepUp.run(m.account_page_step_up_change_password(), () => changePassword(input)),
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

/**
 * A cancelled step-up is not a failure: the person was asked to prove who
 * they are, said no, and nothing happened. It is dropped here rather than
 * worded, so no dialog is left showing an error for something it did not do.
 */
const quietError = (error: unknown) => (isStepUpCancelled(error) ? null : error)

/** The first real failure among some mutations, as a sentence. */
function failureOf(...mutations: { error: unknown }[]): string | null {
  for (const mutation of mutations) {
    const error = quietError(mutation.error)
    if (error) return describeError(error)
  }
  return null
}

/**
 * What a passkey attempt that did not work says (M6.2). A prompt the person
 * dismissed, one that timed out and the server's own
 * `passkey_registration_failed` are the same sentence: nothing was added, and
 * the code is never shown raw.
 */
function passkeyFailure(error: unknown): string | null {
  if (quietError(error) === null) return null
  if (error instanceof PasskeyAbandoned) return m.account_security_passkey_failed()
  const described = describeError(error)
  return described === m.error_passkey_registration_failed()
    ? m.account_security_passkey_failed()
    : described
}

/** The base32 secret in groups of four, as M6.1 shows it, so it can be read
 * aloud and typed by hand. */
const groupSecret = (secret: string) => secret.replace(/(.{4})(?=.)/g, '$1 ')

/** One row of the Security card: an icon, a title with a line under it, and
 * whatever control belongs to it (M5.2). */
function SecurityRow({
  icon: Icon,
  title,
  children,
  action,
  isMuted,
}: {
  icon: typeof SmartphoneIcon
  title: string
  children: ReactNode
  action?: ReactNode
  isMuted?: boolean
}) {
  return (
    <div
      className={cn(
        'flex flex-wrap items-start gap-3 border-t border-border pt-4 first:border-t-0 first:pt-0',
        isMuted && 'opacity-60',
      )}
    >
      <Icon className="mt-0.5 size-5 shrink-0 text-accent" />
      <div className="min-w-0 flex-1 space-y-1">
        <div className="text-sm font-medium text-foreground">{title}</div>
        {children}
      </div>
      {action}
    </div>
  )
}

/**
 * Two-step verification, passkeys and recovery codes (D06, M5.2). Every write
 * here goes through `stepUp.run`, so a server that wants the session to
 * re-prove itself raises one dialog and the action finishes by itself.
 *
 * The TOTP secret and the recovery codes are shown once and held in this
 * component's state alone: they are the answers to mutations, never a query,
 * so they are never in the query cache, and they are dropped when their
 * dialog closes.
 */
function SecurityCard() {
  const queryClient = useQueryClient()
  const { data: mfa } = useSuspenseQuery(accountMfaQueryOptions)
  const stepUp = useStepUp()
  const [dialog, setDialog] = useState<null | 'totp' | 'passkey'>(null)
  const [renaming, setRenaming] = useState<Passkey | null>(null)
  const [removingPasskey, setRemovingPasskey] = useState<Passkey | null>(null)
  const [removingTotp, setRemovingTotp] = useState(false)
  const [makingCodes, setMakingCodes] = useState(false)
  // Shown once, then gone: never written to storage, a URL or the cache.
  const [codes, setCodes] = useState<string[] | null>(null)

  const invalidate = () => queryClient.invalidateQueries({ queryKey: accountMfaKey })
  const canUsePasskeys = mfa.passkeysAvailable && webauthnAvailable()

  const removeTotpNow = useMutation({
    mutationFn: () => stepUp.run(m.account_security_step_up_remove_authenticator(), removeTotp),
    onSuccess: async () => {
      setRemovingTotp(false)
      await invalidate()
    },
  })
  const removePasskeyNow = useMutation({
    mutationFn: (id: string) =>
      stepUp.run(m.account_security_step_up_remove_passkey(), () => removePasskey(id)),
    onSuccess: async () => {
      setRemovingPasskey(null)
      await invalidate()
    },
  })
  const newCodes = useMutation({
    // `gcTime: 0` drops the answer from the mutation cache the moment this
    // component lets go of it, so ten codes do not sit in memory behind a
    // closed dialog waiting to be garbage-collected on a timer.
    gcTime: 0,
    mutationFn: () => stepUp.run(m.account_security_step_up_new_codes(), regenerateRecoveryCodes),
    onSuccess: async ({ recoveryCodes }) => {
      setMakingCodes(false)
      setCodes(recoveryCodes)
      await invalidate()
    },
  })

  const problem = failureOf(removeTotpNow, removePasskeyNow)

  return (
    <AccountCard
      id="security"
      title={m.account_page_security_title()}
      badge={mfa.enabled ? <Badge variant="success">{m.account_security_on_badge()}</Badge> : null}
    >
      <SecurityRow
        icon={SmartphoneIcon}
        title={m.account_security_authenticator()}
        action={
          mfa.totp ? (
            // M5.2 draws this one "danger ghost"; the library has no such
            // variant and every other destructive button in the app is
            // `danger`, so it is that rather than a second look for one row.
            <Button variant="danger" size="sm" onClick={() => setRemovingTotp(true)}>
              {m.common_remove()}
            </Button>
          ) : (
            <Button variant="outline" size="sm" onClick={() => setDialog('totp')}>
              {m.account_security_authenticator_set_up()}
            </Button>
          )
        }
      >
        <p className="text-sm text-accent">
          {mfa.totp
            ? m.account_security_authenticator_added({
                added: shortDate(mfa.totp.confirmedAt),
                used: mfa.totp.lastUsedAt
                  ? timeAgo(mfa.totp.lastUsedAt)
                  : m.account_security_never_used(),
              })
            : m.account_security_authenticator_none()}
        </p>
      </SecurityRow>

      <SecurityRow
        icon={KeyRoundIcon}
        title={m.account_security_passkeys()}
        isMuted={!mfa.passkeysAvailable}
        action={
          canUsePasskeys ? (
            <Button variant="outline" size="sm" onClick={() => setDialog('passkey')}>
              <PlusIcon />
              {m.account_security_add_passkey()}
            </Button>
          ) : null
        }
      >
        {!mfa.passkeysAvailable ? (
          <p className="text-sm text-accent">{m.account_security_passkeys_unavailable()}</p>
        ) : mfa.passkeys.length === 0 ? (
          <p className="text-sm text-accent">{m.account_security_passkeys_none()}</p>
        ) : (
          <ul className="space-y-1">
            {mfa.passkeys.map((passkey) => (
              <li key={passkey.id} className="flex flex-wrap items-center gap-2 text-sm">
                <span className="min-w-0 flex-1">
                  <bdi>{passkey.name}</bdi>{' '}
                  <Badge variant="shaded">
                    {passkey.synced
                      ? m.account_security_passkey_synced()
                      : m.account_security_passkey_this_device()}
                  </Badge>
                </span>
                <span className="text-xs text-accent">
                  {passkey.lastUsedAt
                    ? m.account_security_passkey_used({ when: timeAgo(passkey.lastUsedAt) })
                    : m.account_security_never_used()}
                </span>
                <DropdownMenu>
                  <DropdownMenuTrigger
                    aria-label={m.account_security_passkey_menu({ name: passkey.name })}
                    className={iconButtonVariants({ variant: 'ghost-muted', size: 'xs' })}
                  >
                    <MoreVerticalIcon />
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem onClick={() => setRenaming(passkey)}>
                      {m.account_security_passkey_rename()}
                    </DropdownMenuItem>
                    <DropdownMenuItem variant="danger" onClick={() => setRemovingPasskey(passkey)}>
                      {m.common_remove()}
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </li>
            ))}
          </ul>
        )}
      </SecurityRow>

      <SecurityRow
        icon={LifeBuoyIcon}
        title={m.account_security_recovery_codes()}
        action={
          mfa.enabled ? (
            <Button variant="outline" size="sm" onClick={() => setMakingCodes(true)}>
              {m.account_security_new_codes()}
            </Button>
          ) : null
        }
      >
        <p className="text-sm text-accent">
          {mfa.enabled
            ? m.account_security_recovery_codes_left({ count: mfa.recoveryCodesRemaining })
            : m.account_security_recovery_codes_none()}
        </p>
      </SecurityRow>

      <FieldError>{problem}</FieldError>

      <TotpDialog
        isOpen={dialog === 'totp'}
        onClose={() => setDialog(null)}
        onEnabled={async (recoveryCodes) => {
          setDialog(null)
          setCodes(recoveryCodes)
          await invalidate()
        }}
      />
      <AddPasskeyDialog
        isOpen={dialog === 'passkey'}
        onClose={() => setDialog(null)}
        onAdded={async (recoveryCodes) => {
          setDialog(null)
          setCodes(recoveryCodes)
          await invalidate()
        }}
      />
      <RenamePasskeyDialog passkey={renaming} onClose={() => setRenaming(null)} />
      <ConfirmDialog
        isOpen={removingTotp}
        onOpenChange={setRemovingTotp}
        onConfirm={() => removeTotpNow.mutate()}
        title={m.account_security_remove_authenticator_title()}
        description={m.account_security_remove_authenticator_description()}
        confirmLabel={m.common_remove()}
        isPending={removeTotpNow.isPending}
        error={quietError(removeTotpNow.error)}
      />
      <ConfirmDialog
        isOpen={removingPasskey !== null}
        onOpenChange={(open) => !open && setRemovingPasskey(null)}
        onConfirm={() => removingPasskey && removePasskeyNow.mutate(removingPasskey.id)}
        title={
          <Rich
            text={m.account_security_remove_passkey_title({ name: removingPasskey?.name ?? '' })}
            tags={{ name: (s) => <bdi>{s}</bdi> }}
          />
        }
        description={m.account_security_remove_passkey_description()}
        confirmLabel={m.common_remove()}
        isPending={removePasskeyNow.isPending}
        error={quietError(removePasskeyNow.error)}
      />
      <ConfirmDialog
        isOpen={makingCodes}
        onOpenChange={setMakingCodes}
        onConfirm={() => newCodes.mutate()}
        variant="primary"
        title={m.account_security_new_codes_title()}
        description={m.account_security_new_codes_description()}
        confirmLabel={m.account_security_new_codes_action()}
        isPending={newCodes.isPending}
        error={quietError(newCodes.error)}
      />
      {/* The codes go when the dialog does, out of this component's state and
          out of the mutation that fetched them: nothing keeps a copy. */}
      <RecoveryCodesDialog
        codes={codes}
        onDone={() => {
          setCodes(null)
          newCodes.reset()
        }}
      />
    </AccountCard>
  )
}

/**
 * Setting up an authenticator (M6.1). The secret arrives once, lives in this
 * component's state while the dialog is open and is dropped with it; the QR
 * code is drawn here from the URI, so the secret never becomes an image the
 * server rendered.
 */
function TotpDialog({
  isOpen,
  onClose,
  onEnabled,
}: {
  isOpen: boolean
  onClose: () => void
  onEnabled: (recoveryCodes: string[] | null) => void
}) {
  const stepUp = useStepUp()
  const [setup, setSetup] = useState<TotpSetup | null>(null)
  const [code, setCode] = useState('')

  // Both of these answer with something shown once, so neither is allowed to
  // outlive the dialog: `gcTime: 0` and the `reset()` in `close` together mean
  // the secret and the codes are gone as soon as this dialog is.
  const start = useMutation({
    gcTime: 0,
    mutationFn: () => stepUp.run(m.account_security_step_up_add_authenticator(), startTotpSetup),
    onSuccess: setSetup,
    // This one runs as the dialog opens, so there is nothing on screen yet: if
    // the person refuses to step up, close rather than leave an empty dialog.
    onError: (error) => {
      if (isStepUpCancelled(error)) dismiss()
    },
  })
  const confirm = useMutation({
    gcTime: 0,
    mutationFn: () =>
      stepUp.run(m.account_security_step_up_add_authenticator(), () => confirmTotp(code)),
    onSuccess: ({ recoveryCodes }) => {
      close()
      onEnabled(recoveryCodes)
    },
  })

  // Asked for as the dialog opens, and never again while it is open: starting
  // twice would replace the secret the person has already scanned.
  useEffect(() => {
    if (isOpen && !start.isPending && start.isIdle) start.mutate()
  }, [isOpen, start])

  function close() {
    setSetup(null)
    setCode('')
    start.reset()
    confirm.reset()
  }

  function dismiss() {
    close()
    onClose()
  }

  const problem = failureOf(start, confirm)

  return (
    <Dialog open={isOpen} onOpenChange={(open) => !open && dismiss()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.account_security_totp_title()}</DialogTitle>
        </DialogHeader>
        {setup === null ? (
          <div className="flex justify-center py-8">
            {problem ? <FieldError>{problem}</FieldError> : <Spinner className="text-accent" />}
          </div>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault()
              confirm.mutate()
            }}
            className="contents"
          >
            <div className="space-y-2">
              <p className="text-sm">
                <span className="me-2 font-semibold">{m.account_security_totp_step_one_n()}</span>
                {m.account_security_totp_step_one()}
              </p>
              <div className="flex flex-wrap items-start gap-4">
                <QrCode
                  value={setup.otpauthUri}
                  label={m.account_security_totp_qr_label()}
                  className="size-36"
                />
                <div className="min-w-0 flex-1 space-y-2">
                  <div className="text-sm font-medium text-label">
                    {m.account_security_totp_key()}
                  </div>
                  <code dir="ltr" className="block font-mono text-sm break-all select-all">
                    {groupSecret(setup.secret)}
                  </code>
                  <CopyTextButton
                    value={setup.secret}
                    variant="ghost"
                    label={m.account_security_totp_copy_key()}
                  />
                </div>
              </div>
            </div>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="totp-code">
                  <span className="me-2 font-semibold">{m.account_security_totp_step_two_n()}</span>
                  {m.account_security_totp_step_two()}
                </FieldLabel>
                <OtpInput
                  id="totp-code"
                  value={code}
                  onChange={setCode}
                  autoFocus
                  isError={confirm.isError}
                />
              </Field>
              <FieldError>{problem}</FieldError>
            </FieldGroup>
            <DialogFooter>
              <Button variant="ghost" isDisabled={confirm.isPending} onClick={dismiss}>
                {m.common_cancel()}
              </Button>
              <Button
                type="submit"
                variant="primary"
                isPending={confirm.isPending}
                isDisabled={code.length < 6}
              >
                {m.account_security_totp_turn_on()}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

/**
 * Adding a passkey (M6.2): the browser's own sheet, then a name. A cancelled
 * or timed-out prompt says so in plain words; `passkey_registration_failed` is
 * never shown raw.
 */
function AddPasskeyDialog({
  isOpen,
  onClose,
  onAdded,
}: {
  isOpen: boolean
  onClose: () => void
  onAdded: (recoveryCodes: string[] | null) => void
}) {
  const stepUp = useStepUp()
  const [credential, setCredential] = useState<unknown>(null)
  const [name, setName] = useState('')

  const ask = useMutation({
    mutationFn: () =>
      stepUp.run(m.account_security_step_up_add_passkey(), async () => {
        const { publicKey } = await passkeyRegistrationOptions()
        return createCredential(publicKey)
      }),
    onSuccess: (made) => {
      setCredential(made)
      setName(suggestedPasskeyName(made, m.account_security_passkey_this_device_name()))
    },
    // Asked for as the dialog opens, before there is anything to look at: a
    // refused step-up closes it rather than leaving an empty dialog behind.
    onError: (error) => {
      if (isStepUpCancelled(error)) dismiss()
    },
  })
  const save = useMutation({
    // It answers with the ten recovery codes when this is the first factor.
    gcTime: 0,
    mutationFn: () =>
      stepUp.run(m.account_security_step_up_add_passkey(), () =>
        addPasskey({ credential, name: name.trim() }),
      ),
    onSuccess: ({ recoveryCodes }) => {
      close()
      onAdded(recoveryCodes)
    },
  })

  useEffect(() => {
    if (isOpen && ask.isIdle) ask.mutate()
  }, [isOpen, ask])

  function close() {
    setCredential(null)
    setName('')
    ask.reset()
    save.reset()
  }

  function dismiss() {
    close()
    onClose()
  }

  const synced = credential === null ? null : credentialSynced(credential)

  return (
    <Dialog open={isOpen} onOpenChange={(open) => !open && dismiss()}>
      <DialogContent>
        {credential === null ? (
          <>
            <DialogHeader>
              <DialogTitle>{m.account_security_passkey_add_title()}</DialogTitle>
              <DialogDescription>{m.account_security_passkey_add_description()}</DialogDescription>
            </DialogHeader>
            {ask.isError ? (
              <FieldError>{passkeyFailure(ask.error)}</FieldError>
            ) : (
              <div className="flex items-center gap-3 rounded-md border border-border bg-container p-4">
                <Spinner className="text-primary" />
                <div>
                  <div className="text-sm font-medium">{m.account_security_passkey_waiting()}</div>
                  <div className="text-xs text-accent">
                    {m.account_security_passkey_waiting_hint()}
                  </div>
                </div>
              </div>
            )}
            <DialogFooter>
              <Button variant="ghost" onClick={dismiss}>
                {m.common_cancel()}
              </Button>
              {ask.isError ? (
                <Button variant="primary" onClick={() => ask.mutate()}>
                  {m.account_security_passkey_try_again()}
                </Button>
              ) : null}
            </DialogFooter>
          </>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault()
              save.mutate()
            }}
            className="contents"
          >
            <DialogHeader>
              <DialogTitle>{m.account_security_passkey_name_title()}</DialogTitle>
            </DialogHeader>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="passkey-name">
                  {m.account_security_passkey_name_label()}
                </FieldLabel>
                <Input
                  id="passkey-name"
                  dir="auto"
                  required
                  autoFocus
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
                <FieldDescription>
                  {m.account_security_passkey_name_hint()}{' '}
                  {synced === null ? null : (
                    <Badge variant="shaded">
                      {synced
                        ? m.account_security_passkey_synced()
                        : m.account_security_passkey_this_device()}
                    </Badge>
                  )}
                </FieldDescription>
              </Field>
              <FieldError>{failureOf(save)}</FieldError>
            </FieldGroup>
            <DialogFooter>
              <Button
                type="submit"
                variant="primary"
                isPending={save.isPending}
                isDisabled={name.trim() === ''}
              >
                {m.common_save()}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

function RenamePasskeyDialog({
  passkey,
  onClose,
}: {
  passkey: Passkey | null
  onClose: () => void
}) {
  return (
    <Dialog open={passkey !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.account_security_passkey_rename_title()}</DialogTitle>
        </DialogHeader>
        {/* Keyed on the passkey, so the field starts at that one's name
            rather than being pushed there after the dialog has opened. */}
        {passkey ? (
          <RenamePasskeyForm key={passkey.id} passkey={passkey} onClose={onClose} />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function RenamePasskeyForm({ passkey, onClose }: { passkey: Passkey; onClose: () => void }) {
  const queryClient = useQueryClient()
  const stepUp = useStepUp()
  const [name, setName] = useState(passkey.name)

  const rename = useMutation({
    mutationFn: () =>
      stepUp.run(m.account_security_step_up_rename_passkey(), () =>
        renamePasskey(passkey.id, name.trim()),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: accountMfaKey })
      onClose()
    },
  })

  return (
    <>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          rename.mutate()
        }}
        className="contents"
      >
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="passkey-rename">
              {m.account_security_passkey_name_label()}
            </FieldLabel>
            <Input
              id="passkey-rename"
              dir="auto"
              required
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <FieldError>{failureOf(rename)}</FieldError>
        </FieldGroup>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose} isDisabled={rename.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            type="submit"
            variant="primary"
            isPending={rename.isPending}
            isDisabled={name.trim() === ''}
          >
            {m.common_save()}
          </Button>
        </DialogFooter>
      </form>
    </>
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
