import { useState } from 'react';
import { Button } from '@/components/primitive';
import { RoleDialog } from '@/components/platform';
import type { RoleDraft } from '@/components/platform';
import { slugify } from '@/lib/api';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Role dialog',
  description:
    'Name, slug and description for a new custom role; its rules come next, in the editor. The slug follows the name until it is typed in by hand. Opened from a built-in role it is a duplicate, and starts from that role’s name and rules.',
};

const developer = { name: 'Developer', description: 'Everything in the secrets.' };

export default function RoleDialogStory() {
  const [open, setOpen] = useState<'new' | 'duplicate' | null>(null);
  const [pending, setPending] = useState(false);
  const [made, setMade] = useState<RoleDraft | null>(null);

  function submit(draft: RoleDraft) {
    setPending(true);
    // The gallery talks to no server: a timer stands in for the round trip.
    setTimeout(() => {
      setPending(false);
      setMade(draft);
      setOpen(null);
    }, 600);
  }

  return (
    <>
      <Example label="New and duplicate">
        <Row>
          <Button variant="primary" onClick={() => setOpen('new')}>
            New role
          </Button>
          <Button onClick={() => setOpen('duplicate')}>Duplicate as custom role</Button>
        </Row>
        {made ? (
          <p className="mt-3 text-sm text-accent">
            Created {made.name} ({made.slug}).
          </p>
        ) : null}
        <RoleDialog
          isOpen={open !== null}
          onOpenChange={(o) => setOpen(o ? open : null)}
          from={open === 'duplicate' ? developer : null}
          isPending={pending}
          onSubmit={submit}
        />
      </Example>
      <Example label="Slugs it suggests">
        <ul className="space-y-1 font-mono text-sm">
          {['Jellyfin operator', 'Read-only, prod', 'Café staff'].map((name) => (
            <li key={name}>
              {name} → {slugify(name)}
            </li>
          ))}
        </ul>
      </Example>
    </>
  );
}
