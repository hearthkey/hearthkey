import { KeyName } from '@/components/platform';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Key name',
  description:
    'A secret key with its path in muted type and its last segment in full weight, so a column of keys reads by name first.',
};

export default function KeyNameStory() {
  return (
    <Example label="Keys">
      <Stack className="gap-1.5">
        <KeyName name="DATABASE_URL" />
        <KeyName name="app/DATABASE_URL" />
        <KeyName name="jellyfin/media/LIBRARY_TOKEN" />
        <KeyName name="shared/certs/wildcard.example.com/fullchain.pem" />
      </Stack>
    </Example>
  );
}
