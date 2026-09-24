import { Input } from '@/components/primitive';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Input',
  description:
    'A single-line field. Three heights, a monospace variant for keys and patterns, and an error state that colours the border and the focus ring.',
};

export default function InputStory() {
  return (
    <>
      <Example label="Sizes">
        <Stack className="max-w-sm">
          <Input size="sm" placeholder="sm" />
          <Input size="md" placeholder="md (default)" />
          <Input size="lg" placeholder="lg, for the auth screens" />
        </Stack>
      </Example>
      <Example label="Monospace" note="isMono, for keys, patterns and ids.">
        <Stack className="max-w-sm">
          <Input isMono placeholder="jellyfin/DB_PASSWORD" />
          <Input isMono defaultValue="app/*" />
        </Stack>
      </Example>
      <Example label="States">
        <Stack className="max-w-sm">
          <Input isError defaultValue="not a valid key" />
          <Input disabled defaultValue="disabled" />
          <Input readOnly defaultValue="read only" />
        </Stack>
      </Example>
    </>
  );
}
