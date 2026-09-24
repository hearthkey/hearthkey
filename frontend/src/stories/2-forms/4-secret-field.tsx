import { useState } from 'react';
import { SecretField } from '@/components/platform';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Secret field',
  description:
    'The value of a secret, readable while the cursor is in it or after Reveal until Hide. With onLoad it starts masked and fetches on first focus or reveal; without, it is a plain new value. Click into each one.',
};

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));

function Existing({ fails = false }: { fails?: boolean }) {
  const [value, setValue] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  return (
    <SecretField
      label="Value"
      hint="leave untouched to keep the current value"
      value={value}
      onChange={setValue}
      isLoading={loading}
      error={error}
      onLoad={async () => {
        setLoading(true);
        setError(null);
        await wait(700);
        setLoading(false);
        if (fails) {
          setError('The server did not answer.');
          throw new Error('unreachable');
        }
        setValue('hunter2\n# second line');
      }}
    />
  );
}

function Fresh() {
  const [value, setValue] = useState('');
  return <SecretField label="Value" value={value} onChange={setValue} />;
}

export default function SecretFieldStory() {
  return (
    <>
      <Example label="An existing secret" note="masked until focused; loads with a short delay.">
        <Stack className="max-w-md">
          <Existing />
        </Stack>
      </Example>
      <Example
        label="A new secret"
        note="no onLoad, so it is editable at once and still masks on blur."
      >
        <Stack className="max-w-md">
          <Fresh />
        </Stack>
      </Example>
      <Example
        label="When loading fails"
        note="the field blurs and the caller's error shows under it."
      >
        <Stack className="max-w-md">
          <Existing fails />
        </Stack>
      </Example>
    </>
  );
}
