import * as React from 'react'
import { EyeIcon, EyeOffIcon } from 'lucide-react'
import { Button } from '@/components/primitive'
import { CopyTextButton } from '@/components/primitive'
import { Field, FieldError, FieldLabel } from '@/components/primitive'
import { Input } from '@/components/primitive'
import { TextArea } from '@/components/primitive'

type SecretFieldProps = {
  label: string
  hint?: React.ReactNode
  value: string
  onChange: (value: string) => void
  /** Fetches the real value before it is first shown, so nothing loads that nobody asked to see. */
  onReveal?: () => Promise<void>
  isRevealing?: boolean
  error?: React.ReactNode
  placeholder?: string
  autoFocus?: boolean
}

/** A value that starts masked and can be revealed, edited in the open, and copied. */
function SecretField({
  label,
  hint,
  value,
  onChange,
  onReveal,
  isRevealing,
  error,
  placeholder,
  autoFocus,
}: SecretFieldProps) {
  const id = React.useId()
  const [shown, setShown] = React.useState(false)

  async function toggle() {
    if (shown) {
      setShown(false)
      return
    }
    try {
      if (onReveal) await onReveal()
      setShown(true)
    } catch {
      // the caller reports the failure through `error`
    }
  }

  return (
    <Field>
      <FieldLabel htmlFor={id} hint={hint}>
        {label}
      </FieldLabel>
      {shown ? (
        <TextArea
          id={id}
          isMono
          value={value}
          onChange={(e) => onChange(e.target.value)}
          rows={Math.min(8, Math.max(2, value.split('\n').length))}
          spellCheck={false}
          autoFocus={autoFocus}
        />
      ) : (
        <Input
          id={id}
          type="password"
          isMono
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          autoComplete="off"
          spellCheck={false}
          autoFocus={autoFocus}
        />
      )}
      <FieldError>{error}</FieldError>
      <div className="flex gap-2">
        <Button variant="outline" size="sm" onClick={toggle} isPending={isRevealing}>
          {shown ? <EyeOffIcon /> : <EyeIcon />}
          {shown ? 'Hide' : 'Reveal'}
        </Button>
        {shown && value ? <CopyTextButton value={value} /> : null}
      </div>
    </Field>
  )
}

export { SecretField, type SecretFieldProps }
