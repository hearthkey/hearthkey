import { useState } from 'react'
import { Button } from './ui'

/** Copies text to the clipboard and says so for a moment. */
export function CopyButton({
  text,
  label = 'Copy',
  size = 'sm',
}: {
  text: string
  label?: string
  size?: 'sm' | 'md'
}) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
      setTimeout(() => setCopied(false), 1800)
    } catch {
      // Clipboard access can be refused; the text stays selectable.
    }
  }
  return (
    <Button variant="secondary" size={size} onClick={copy} aria-live="polite">
      {copied ? 'Copied' : label}
    </Button>
  )
}

/** A value meant to be copied: monospace, selectable in one click, with a copy button. */
export function CopyBox({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div className="mb-1 text-sm font-medium">{label}</div>
      <div className="flex items-start gap-2">
        <code
          onClick={(e) => {
            const range = document.createRange()
            range.selectNodeContents(e.currentTarget)
            window.getSelection()?.removeAllRanges()
            window.getSelection()?.addRange(range)
          }}
          className="block min-w-0 flex-1 rounded-md border border-stone-300 bg-stone-50 px-3 py-2 font-mono text-[14px] break-all select-all dark:border-stone-700 dark:bg-stone-900"
        >
          {value}
        </code>
        <CopyButton text={value} size="md" />
      </div>
    </div>
  )
}
