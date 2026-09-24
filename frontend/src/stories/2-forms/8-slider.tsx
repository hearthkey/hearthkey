import { useState } from 'react';
import { MinusIcon, PlusIcon } from 'lucide-react';
import { Slider } from '@/components/primitive';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Slider',
  description:
    'One value dragged along a track, for a setting with no numbers worth typing. `label` names the thumb, since a slider usually sits between two marks rather than under a written label; arrow keys step by `step`, Page Up and Page Down by `largeStep`.',
};

function Zoom() {
  const [value, setValue] = useState(1.6);
  return (
    <div className="flex w-72 items-center gap-3">
      <MinusIcon aria-hidden="true" className="size-4 shrink-0 text-accent" />
      <Slider
        label="Zoom"
        min={1}
        max={4}
        step={0.1}
        largeStep={0.5}
        value={value}
        onValueChange={setValue}
      />
      <PlusIcon aria-hidden="true" className="size-4 shrink-0 text-accent" />
    </div>
  );
}

export default function SliderStory() {
  return (
    <Stack>
      <Example label="Between two marks" note="the photo cropper's zoom.">
        <Zoom />
      </Example>
      <Example label="Whole numbers, and disabled">
        <Stack className="w-72">
          <Slider label="Copies" min={0} max={10} defaultValue={4} />
          <Slider label="Copies" min={0} max={10} defaultValue={4} disabled />
        </Stack>
      </Example>
    </Stack>
  );
}
