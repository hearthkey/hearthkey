import * as React from 'react'
import {
  CopyTextButton,
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  Spinner,
  TextArea,
} from '@/components/primitive'

/** Attributes that keep password managers and browser autofill away from a field. */
export const noAutofill = {
  autoComplete: 'off',
  spellCheck: false,
  'data-bwignore': true,
  'data-1p-ignore': true,
  'data-lpignore': 'true',
  'data-form-type': 'other',
} as const

type SecretFieldProps = {
  label: string
  hint?: React.ReactNode
  value: string
  onChange: (value: string) => void
  /**
   * Loads the real value the first time the field is focused, so nothing is
   * fetched that nobody asked to see. Until then the field shows a mask.
   */
  onLoad?: () => Promise<void>
  isLoading?: boolean
  error?: React.ReactNode
  autoFocus?: boolean
}

const MASK = '••••••••'

/**
 * A value that is readable only while the cursor is in it. Out of focus it
 * shows dots; the real text is in React state, never in a password input, so
 * password managers have nothing to attach to.
 */
function SecretField({
  label,
  hint,
  value,
  onChange,
  onLoad,
  isLoading,
  error,
  autoFocus,
}: SecretFieldProps) {
  const id = React.useId()
  const [focused, setFocused] = React.useState(false)
  const [loaded, setLoaded] = React.useState(!onLoad)
  const ref = React.useRef<HTMLTextAreaElement>(null)

  async function focus() {
    setFocused(true)
    if (loaded) return
    try {
      await onLoad?.()
      setLoaded(true)
    } catch {
      ref.current?.blur() // the caller reports the failure through `error`
    }
  }

  const shown = focused && loaded
  const display = shown ? value : value === '' && loaded ? '' : MASK

  return (
    <Field>
      <FieldLabel htmlFor={id} hint={hint}>
        {label}
      </FieldLabel>
      <div className="relative">
        <TextArea
          ref={ref}
          id={id}
          isMono
          value={display}
          onChange={(e) => {
            if (shown) onChange(e.target.value)
          }}
          onFocus={focus}
          onBlur={() => setFocused(false)}
          readOnly={!shown}
          rows={Math.min(8, Math.max(2, display.split('\n').length))}
          autoFocus={autoFocus}
          aria-busy={isLoading || undefined}
          className={shown ? undefined : 'tracking-widest text-muted'}
          {...noAutofill}
        />
        {isLoading ? <Spinner size="xs" className="absolute top-3 right-3 text-accent" /> : null}
      </div>
      <FieldError>{error}</FieldError>
      <div className="flex items-center gap-2">
        {loaded && value ? <CopyTextButton value={value} /> : null}
        <FieldDescription>
          {loaded ? 'Shown while you are editing it.' : 'Click to load and edit the current value.'}
        </FieldDescription>
      </div>
    </Field>
  )
}

export { SecretField, type SecretFieldProps }
