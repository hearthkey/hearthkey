import { useState } from 'react';
import { Field, FieldLabel, Input } from '@/components/primitive';
import { PasswordStrengthMeter } from '@/components/platform';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Password strength meter',
  description:
    'Four segments filled by length and character variety, under a password field. Type to see it move; it never sends the password anywhere.',
};

export default function PasswordStrengthMeterStory() {
  const [password, setPassword] = useState('');
  return (
    <Example label="Live">
      <Stack className="max-w-xs">
        <Field>
          <FieldLabel htmlFor="pw-story">Password</FieldLabel>
          <Input
            id="pw-story"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          <PasswordStrengthMeter password={password} />
        </Field>
      </Stack>
    </Example>
  );
}
