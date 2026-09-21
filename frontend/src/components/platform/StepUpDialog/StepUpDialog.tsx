import * as React from 'react'
import { useMutation } from '@tanstack/react-query'
import { KeyRoundIcon } from 'lucide-react'
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
} from '@/components/primitive'
import {
  describeError,
  stepUp,
  stepUpPasskeyOptions,
  stepUpRequirement,
  stepUpWithPasskey,
  type StepUpRequirement,
} from '@/lib/api'
import { getCredential, webauthnAvailable } from '@/lib/webauthn'
import { m } from '@/paraglide/messages'
import { OtpInput } from '../OtpInput'

/**
 * Step-up (D06, M6.3). Adding or removing a factor, making new recovery
 * codes, and changing the password or the email all need the session to have
 * re-proved itself in the last ten minutes; signing in does not count. The
 * server answers 403 `step_up_required`, this provider raises one dialog, and
 * the action the person asked for runs again by itself.
 */

/** Thrown into the caller's mutation when the person cancels the dialog: the
 * action never happened, and there is nothing to word as a failure. */
export class StepUpCancelled extends Error {
  constructor() {
    super('step-up was cancelled')
    this.name = 'StepUpCancelled'
  }
}

export const isStepUpCancelled = (error: unknown) => error instanceof StepUpCancelled

export interface StepUpRunner {
  /**
   * Runs `action`. If the server refuses until the session steps up, raises
   * the dialog, waits for it, and runs `action` once more — so the person
   * never repeats what they asked for. `reason` is the sentence under the
   * title, which says what is about to happen.
   */
  run<T>(reason: string, action: () => Promise<T>): Promise<T>
}

const StepUpContext = React.createContext<StepUpRunner | null>(null)

/** The runner for the page's mutations. Outside a provider it simply runs the
 * action, so a page that raises no step-up needs no provider. */
export function useStepUp(): StepUpRunner {
  const runner = React.useContext(StepUpContext)
  return runner ?? passthrough
}

const passthrough: StepUpRunner = { run: (_reason, action) => action() }

interface Prompt extends StepUpRequirement {
  reason: string
  resolve: () => void
  reject: (error: unknown) => void
}

export function StepUpProvider({ children }: { children: React.ReactNode }) {
  const [prompt, setPrompt] = React.useState<Prompt | null>(null)

  const runner = React.useMemo<StepUpRunner>(
    () => ({
      async run(reason, action) {
        try {
          return await action()
        } catch (error) {
          const needed = stepUpRequirement(error)
          if (!needed) throw error
          await new Promise<void>((resolve, reject) => {
            setPrompt({ ...needed, reason, resolve, reject })
          })
          // Once only: a second refusal is a real failure, not a loop.
          return await action()
        }
      },
    }),
    [],
  )

  const close = (settle: (p: Prompt) => void) => {
    setPrompt((current) => {
      if (current) settle(current)
      return null
    })
  }

  return (
    <StepUpContext.Provider value={runner}>
      {children}
      <Dialog
        open={prompt !== null}
        onOpenChange={(open) => {
          if (!open) close((p) => p.reject(new StepUpCancelled()))
        }}
      >
        <DialogContent>
          {prompt ? (
            // Keyed on the prompt, so the password and the code are fresh
            // fields every time rather than whatever was typed before.
            <StepUpForm
              key={prompt.reason}
              prompt={prompt}
              onCancel={() => close((p) => p.reject(new StepUpCancelled()))}
              onDone={() => close((p) => p.resolve())}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </StepUpContext.Provider>
  )
}

/** A rule with "or" in the middle, between the passkey button and the fields
 * (M6.3). Local to this dialog until a second screen needs one. */
function OrDivider() {
  return (
    <div className="flex items-center gap-3 text-xs text-accent">
      <span className="h-px flex-1 bg-border" />
      {m.step_up_or()}
      <span className="h-px flex-1 bg-border" />
    </div>
  )
}

function StepUpForm({
  prompt,
  onCancel,
  onDone,
}: {
  prompt: Prompt
  onCancel: () => void
  onDone: () => void
}) {
  const [password, setPassword] = React.useState('')
  const [code, setCode] = React.useState('')
  const passkeyOffered = prompt.methods.includes('passkey') && webauthnAvailable()

  const withPassword = useMutation({
    mutationFn: () => stepUp(prompt.totpRequired ? { password, code } : { password }),
    onSuccess: onDone,
  })
  const withPasskey = useMutation({
    mutationFn: async () => {
      const { publicKey } = await stepUpPasskeyOptions()
      return stepUpWithPasskey(await getCredential(publicKey))
    },
    onSuccess: onDone,
  })

  const pending = withPassword.isPending || withPasskey.isPending
  const problem = withPassword.isError
    ? describeError(withPassword.error)
    : withPasskey.isError
      ? describeError(withPasskey.error)
      : null

  return (
    <>
      <DialogHeader>
        <DialogTitle>{m.step_up_title()}</DialogTitle>
        <DialogDescription>{prompt.reason}</DialogDescription>
      </DialogHeader>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          withPassword.mutate()
        }}
        className="contents"
      >
        <FieldGroup>
          {passkeyOffered ? (
            <>
              <Button
                variant="primary"
                isFullWidth
                isPending={withPasskey.isPending}
                onClick={() => withPasskey.mutate()}
              >
                <KeyRoundIcon />
                {m.step_up_passkey()}
              </Button>
              <OrDivider />
            </>
          ) : null}
          <Field>
            <FieldLabel htmlFor="step-up-password">{m.step_up_password()}</FieldLabel>
            <Input
              id="step-up-password"
              type="password"
              autoComplete="current-password"
              required
              autoFocus
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </Field>
          {prompt.totpRequired ? (
            <Field>
              <FieldLabel htmlFor="step-up-code">{m.step_up_code()}</FieldLabel>
              <OtpInput id="step-up-code" value={code} onChange={setCode} />
            </Field>
          ) : null}
          <FieldError>{problem}</FieldError>
        </FieldGroup>
        <DialogFooter>
          <p className="me-auto self-center text-xs text-accent">{m.step_up_hint()}</p>
          <Button variant="ghost" onClick={onCancel} isDisabled={pending}>
            {m.common_cancel()}
          </Button>
          <Button
            type="submit"
            variant="primary"
            isPending={withPassword.isPending}
            isDisabled={password === '' || (prompt.totpRequired && code.length < 6)}
          >
            {m.step_up_confirm()}
          </Button>
        </DialogFooter>
      </form>
    </>
  )
}
