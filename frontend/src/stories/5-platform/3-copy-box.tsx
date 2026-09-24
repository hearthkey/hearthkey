import { CopyBox } from '@/components/platform';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Copy box',
  description:
    'A value meant to be taken away: monospace, selected whole with one click, with a copy button beside it. The credentials panel is two of these and an env block.',
};

export default function CopyBoxStory() {
  return (
    <Example label="Credentials">
      <Stack className="max-w-md gap-5">
        <CopyBox label="Client id" value="97264f6c-8c1b-4324-8444-9a7d295dfe2d" />
        <CopyBox label="Client secret" value="33lbD3OygpKyneH2IV9JI-XRpaN08XlZ9RJ8fC5WKJc" />
      </Stack>
    </Example>
  );
}
