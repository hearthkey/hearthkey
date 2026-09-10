import * as React from 'react'
import { CheckIcon, CopyIcon } from 'lucide-react'
import { Button } from '../Button'
import { IconButton } from '../IconButton'

function useCopied(): [boolean, () => void] {
  const [copied, setCopied] = React.useState(false)
  React.useEffect(() => {
    if (!copied) return
    const t = setTimeout(() => setCopied(false), 1800)
    return () => clearTimeout(t)
  }, [copied])
  return [copied, () => setCopied(true)]
}

async function copyText(value: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(value)
    return true
  } catch {
    return false // clipboard refused; the text stays selectable
  }
}

type CopyButtonProps = Omit<
  React.ComponentProps<typeof IconButton>,
  'value' | 'children' | 'aria-label'
> & {
  value: string
  'aria-label'?: string
}

/** Icon-only copy control that confirms with a check for a moment. */
function CopyButton({
  value,
  onClick,
  variant = 'ghost-muted',
  size = 'xs',
  ...props
}: CopyButtonProps) {
  const [copied, markCopied] = useCopied()
  return (
    <IconButton
      variant={variant}
      size={size}
      aria-label={copied ? 'Copied' : 'Copy to clipboard'}
      onClick={async (e) => {
        if (await copyText(value)) markCopied()
        onClick?.(e)
      }}
      {...props}
    >
      {copied ? <CheckIcon className="text-success" /> : <CopyIcon />}
    </IconButton>
  )
}

type CopyTextButtonProps = Omit<React.ComponentProps<typeof Button>, 'value' | 'children'> & {
  value: string
  label?: string
}

/** The same, with a word on it, for places where an icon alone is too quiet. */
function CopyTextButton({
  value,
  label = 'Copy',
  onClick,
  variant = 'outline',
  size = 'sm',
  ...props
}: CopyTextButtonProps) {
  const [copied, markCopied] = useCopied()
  return (
    <Button
      variant={variant}
      size={size}
      aria-live="polite"
      onClick={async (e) => {
        if (await copyText(value)) markCopied()
        onClick?.(e)
      }}
      {...props}
    >
      {copied ? <CheckIcon className="text-success" /> : <CopyIcon />}
      {copied ? 'Copied' : label}
    </Button>
  )
}

export { CopyButton, type CopyButtonProps, CopyTextButton, type CopyTextButtonProps, copyText }
