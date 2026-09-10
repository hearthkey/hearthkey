import { useState, type ReactNode } from 'react'
import { Button, inputClass } from './ui'

/**
 * A value field that starts masked. `onReveal`, when given, fetches the real
 * value before showing it, so nothing is loaded that nobody asked to see.
 */
export function SecretField({
  label,
  hint,
  value,
  onChange,
  onReveal,
  revealing,
  placeholder,
  autoFocus,
}: {
  label: string
  hint?: ReactNode
  value: string
  onChange: (v: string) => void
  onReveal?: () => Promise<void>
  revealing?: boolean
  placeholder?: string
  autoFocus?: boolean
}) {
  const [shown, setShown] = useState(false)

  async function toggle() {
    if (shown) {
      setShown(false)
      return
    }
    if (onReveal) await onReveal()
    setShown(true)
  }

  return (
    <div>
      <label className="block">
        <span className="text-sm font-medium">{label}</span>
        {hint ? <span className="ml-2 text-sm text-stone-500">{hint}</span> : null}
        {shown ? (
          <textarea
            value={value}
            onChange={(e) => onChange(e.target.value)}
            rows={Math.min(8, Math.max(2, value.split('\n').length))}
            spellCheck={false}
            autoFocus={autoFocus}
            className={`mt-1.5 font-mono text-[14px] ${inputClass}`}
          />
        ) : (
          <input
            type="password"
            value={value}
            onChange={(e) => onChange(e.target.value)}
            placeholder={placeholder}
            autoComplete="off"
            spellCheck={false}
            autoFocus={autoFocus}
            className={`mt-1.5 font-mono ${inputClass}`}
          />
        )}
      </label>
      <div className="mt-2 flex gap-2">
        <Button variant="secondary" size="sm" onClick={toggle} disabled={revealing}>
          {revealing ? 'Loading…' : shown ? 'Hide' : 'Reveal'}
        </Button>
        {shown && value ? <CopyValue value={value} /> : null}
      </div>
    </div>
  )
}

function CopyValue({ value }: { value: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <Button
      variant="secondary"
      size="sm"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value)
          setCopied(true)
          setTimeout(() => setCopied(false), 1800)
        } catch {
          // clipboard refused; the textarea is selectable
        }
      }}
    >
      {copied ? 'Copied' : 'Copy'}
    </Button>
  )
}
