import { StatusCard } from '@/components/platform';
import type { ServerStatus } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Status card',
  description:
    'What the server says about itself, in the account menu. Two shapes: a bundled UI and an external one.',
};

const base: ServerStatus = {
  name: 'hearthkey',
  version: '0.3.1',
  commit: 'c4f2a9e',
  date: '2026-09-04T18:12:00Z',
  uptime: '3d 4h',
  database: 'ok',
  ui: '0.3.1',
  setupRequired: false,
  setupTokenRequired: false,
  dataKeyVersion: 1,
  publicUrl: 'https://hearthkey.example',
  mailConfigured: true,
  passkeysAvailable: true,
  licensed: false,
  features: { organizations: false },
};

export default function StatusCardStory() {
  return (
    <>
      <Example label="Bundled UI">
        <StatusCard status={base} />
      </Example>
      <Example label="External UI, database down">
        <StatusCard
          status={{ ...base, ui: 'none', webUrl: 'http://localhost:5173', database: 'unavailable' }}
        />
      </Example>
    </>
  );
}
