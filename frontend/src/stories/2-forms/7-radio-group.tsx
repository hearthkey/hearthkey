import { useState } from 'react';
import { RadioGroup, RadioGroupItem } from '@/components/primitive';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Radio group',
  description:
    'Mutually exclusive choices, each with its own description underneath, as the instance settings page uses them.',
};

export default function RadioGroupStory() {
  const [value, setValue] = useState('everyone');
  return (
    <Example label="With descriptions" className="max-w-md">
      <RadioGroup value={value} onValueChange={(v) => setValue(v as string)}>
        {[
          { value: 'off', title: 'Optional', description: 'People choose for themselves.' },
          { value: 'admins', title: 'Required for instance admins', description: null },
          {
            value: 'everyone',
            title: 'Required for everyone',
            description: '3 users have none yet. Nobody is signed out.',
          },
        ].map((option) => (
          <label key={option.value} className="flex items-start gap-3 text-sm">
            <RadioGroupItem value={option.value} />
            <span>
              <span className="font-medium text-foreground">{option.title}</span>
              {option.description ? (
                <span className="block text-accent">{option.description}</span>
              ) : null}
            </span>
          </label>
        ))}
      </RadioGroup>
    </Example>
  );
}
