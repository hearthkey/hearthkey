import { useState } from 'react';
import { EnvironmentPicker } from '@/components/platform';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Environment picker',
  description:
    'Which environments, several at once, shown as chips: where a new secret is written, and which ones a project offers first. The chosen ones come back in the project order whatever order they were picked in.',
};

const environments = [
  { slug: 'dev', name: 'Development' },
  { slug: 'staging', name: 'Staging' },
  { slug: 'prod', name: 'Production' },
];

export default function EnvironmentPickerStory() {
  const [one, setOne] = useState<string[]>(['dev']);
  const [several, setSeveral] = useState<string[]>(['dev', 'prod']);
  const [none, setNone] = useState<string[]>([]);
  return (
    <div className="space-y-6">
      <Example label="One environment">
        <EnvironmentPicker environments={environments} value={one} onChange={setOne} />
      </Example>
      <Example label="Several">
        <EnvironmentPicker environments={environments} value={several} onChange={setSeveral} />
      </Example>
      <Example label="None chosen" note="the placeholder asks for one">
        <EnvironmentPicker environments={environments} value={none} onChange={setNone} />
      </Example>
      <Example label="Disabled">
        <EnvironmentPicker
          environments={environments}
          value={['staging']}
          onChange={() => {}}
          isDisabled
        />
      </Example>
    </div>
  );
}
