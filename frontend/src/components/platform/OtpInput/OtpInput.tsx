import * as React from 'react';
import { cn } from '@/lib/cn';

interface OtpInputProps extends Omit<React.ComponentProps<'input'>, 'value' | 'onChange'> {
  value: string;
  onChange: (value: string) => void;
  /** How many digits. Six everywhere in this design (D06). */
  length?: number;
  /** Called once the last cell is filled, so a form can submit itself. */
  onComplete?: (value: string) => void;
  isDisabled?: boolean;
  isError?: boolean;
}

/**
 * A one-time code, drawn as cells and typed into one real input (M6.1): paste,
 * a password manager's autofill and a phone's "from Messages" suggestion all
 * work, which none of them do against six inputs that swallow each other's
 * keystrokes.
 *
 * Digits are left-to-right in every locale, so the field is `dir="ltr"` and
 * the cells are laid out in the same order however the page reads.
 */
function OtpInput({
  value,
  onChange,
  length = 6,
  onComplete,
  isDisabled,
  isError,
  className,
  id,
  ...props
}: OtpInputProps) {
  const generated = React.useId();
  const inputId = id ?? generated;
  const digits = value.slice(0, length).split('');
  // The cell the next digit lands in, kept inside the row once it is full.
  const active = Math.min(digits.length, length - 1);

  return (
    <div
      data-slot="otp-input"
      dir="ltr"
      className={cn('group relative w-fit', isDisabled && 'opacity-50', className)}
    >
      <input
        id={inputId}
        type="text"
        inputMode="numeric"
        autoComplete="one-time-code"
        dir="ltr"
        maxLength={length}
        disabled={isDisabled}
        aria-invalid={isError || undefined}
        value={value}
        onChange={(e) => {
          const next = e.target.value.replace(/\D/g, '').slice(0, length);
          onChange(next);
          if (next.length === length) onComplete?.(next);
        }}
        // The real field sits over the cells and is invisible, not hidden: it
        // keeps focus, the caret and every browser affordance the cells draw.
        className="absolute inset-0 z-10 w-full cursor-text bg-transparent text-transparent caret-transparent opacity-0 outline-none"
        {...props}
      />
      <div aria-hidden="true" className="flex items-center gap-1.5">
        {Array.from({ length }, (_, i) => (
          <React.Fragment key={i}>
            {i > 0 && i * 2 === length ? <span className="w-1.5" /> : null}
            <span
              data-slot="otp-cell"
              data-filled={digits[i] ? '' : undefined}
              className={cn(
                'flex h-11 w-9 items-center justify-center rounded-md border border-border bg-container font-mono text-lg text-foreground transition-colors',
                isError && 'border-danger',
                // The cell the caret is in lights up, but only while the field
                // behind the cells actually holds focus.
                !isDisabled &&
                  i === active &&
                  'group-focus-within:border-ring group-focus-within:ring-[3px] group-focus-within:ring-ring/30',
              )}
            >
              {digits[i] ?? ''}
            </span>
          </React.Fragment>
        ))}
      </div>
    </div>
  );
}

export { OtpInput };
export type { OtpInputProps };
