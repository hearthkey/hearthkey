import * as React from 'react';
import { EyeIcon, EyeOffIcon } from 'lucide-react';
import {
  Button,
  CopyTextButton,
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  Spinner,
  TextArea,
} from '@/components/primitive';
import { m } from '@/paraglide/messages';

/** Attributes that keep password managers and browser autofill away from a field. */
export const noAutofill = {
  autoComplete: 'off',
  spellCheck: false,
  'data-bwignore': true,
  'data-1p-ignore': true,
  'data-lpignore': 'true',
  'data-form-type': 'other',
} as const;

type SecretFieldProps = {
  label: string;
  hint?: React.ReactNode;
  value: string;
  onChange: (value: string) => void;
  /**
   * Loads the real value the first time the field is focused, so nothing is
   * fetched that nobody asked to see. Until then the field shows a mask.
   */
  onLoad?: () => Promise<void>;
  isLoading?: boolean;
  error?: React.ReactNode;
  autoFocus?: boolean;
};

const MASK = '••••••••';

/**
 * A value that is readable while the cursor is in it, or after Reveal until
 * Hide. Otherwise it shows dots; the real text is in React state, never in a
 * password input, so password managers have nothing to attach to.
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
  const id = React.useId();
  const [focused, setFocused] = React.useState(false);
  const [revealed, setRevealed] = React.useState(false);
  const [loaded, setLoaded] = React.useState(!onLoad);
  const ref = React.useRef<HTMLTextAreaElement>(null);

  /** Fetches the value once; false when the caller's loader failed. */
  async function load(): Promise<boolean> {
    if (loaded) return true;
    try {
      await onLoad?.();
      setLoaded(true);
      return true;
    } catch {
      return false; // the caller reports the failure through `error`
    }
  }

  async function focus() {
    setFocused(true);
    if (!(await load())) ref.current?.blur();
  }

  async function reveal() {
    if (await load()) setRevealed(true);
  }

  const shown = loaded && (focused || revealed);
  const display = shown ? value : value === '' && loaded ? '' : MASK;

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
          // Free text the user typed: the value decides its own direction.
          dir="auto"
          value={display}
          onChange={(e) => {
            if (shown) onChange(e.target.value);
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
        {isLoading ? <Spinner size="xs" className="absolute top-3 end-3 text-accent" /> : null}
      </div>
      <FieldError>{error}</FieldError>
      <div className="flex items-center gap-2">
        <Button
          variant="ghost"
          size="xs"
          onClick={revealed ? () => setRevealed(false) : reveal}
          isPending={isLoading}
          aria-pressed={revealed}
        >
          {revealed ? <EyeOffIcon /> : <EyeIcon />}
          {revealed ? m.common_hide() : m.common_reveal()}
        </Button>
        {loaded && value ? <CopyTextButton value={value} /> : null}
        <FieldDescription>
          {revealed
            ? m.secret_field_shown_until_hidden()
            : loaded
              ? m.secret_field_shown_while_editing()
              : m.secret_field_click_to_load()}
        </FieldDescription>
      </div>
    </Field>
  );
}

export { SecretField };
export type { SecretFieldProps };
