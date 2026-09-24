import { useState } from 'react';
import { Field, FieldDescription, FieldLabel } from '@/components/primitive';
import { OtpInput } from '@/components/platform';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'OTP input',
  description:
    'The six-digit code from an authenticator app. Six cells, one real input behind them, so paste and a password manager still work; try pasting "492031" into any of them. length, isError and isDisabled are the props; onComplete fires when the last cell fills.',
};

function Demo({
  label,
  length = 6,
  isError,
  isDisabled,
}: {
  label: string;
  length?: number;
  isError?: boolean;
  isDisabled?: boolean;
}) {
  const [value, setValue] = useState('');
  const [done, setDone] = useState<string | null>(null);
  return (
    <Field>
      <FieldLabel htmlFor={`otp-${label}`}>{label}</FieldLabel>
      <OtpInput
        id={`otp-${label}`}
        value={value}
        onChange={(v) => {
          setValue(v);
          setDone(null);
        }}
        length={length}
        isError={isError}
        isDisabled={isDisabled}
        onComplete={setDone}
      />
      <FieldDescription>{done ? `complete: ${done}` : 'waiting'}</FieldDescription>
    </Field>
  );
}

export default function OtpInputStory() {
  return (
    <Example label="Six digits" note="letters are dropped as they are typed.">
      <Stack>
        <Demo label="Code from your authenticator app" />
        <Demo label="Wrong code" isError />
        <Demo label="While it is being checked" isDisabled />
        <Demo label="Four digits" length={4} />
      </Stack>
    </Example>
  );
}
