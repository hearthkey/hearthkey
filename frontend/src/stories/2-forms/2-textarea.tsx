import { TextArea } from '@/components/primitive';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Text area',
  description:
    'The multi-line field, plain or monospace. SecretField is built on the monospace one.',
};

export default function TextAreaStory() {
  return (
    <>
      <Example label="Plain">
        <Stack className="max-w-md">
          <TextArea placeholder="A comment about this secret" />
        </Stack>
      </Example>
      <Example label="Monospace" note="isMono; rows follow the content in SecretField.">
        <Stack className="max-w-md">
          <TextArea
            isMono
            rows={3}
            defaultValue={'-----BEGIN KEY-----\nMIIB…\n-----END KEY-----'}
          />
        </Stack>
      </Example>
      <Example label="States">
        <Stack className="max-w-md">
          <TextArea isError defaultValue="too long" rows={2} />
          <TextArea disabled defaultValue="disabled" rows={2} />
        </Stack>
      </Example>
    </>
  );
}
