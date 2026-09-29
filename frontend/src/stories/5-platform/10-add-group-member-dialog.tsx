import { useState } from 'react';
import { Button } from '@/components/primitive';
import { AddGroupMemberDialog } from '@/components/platform';
import type { PersonRef } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Add group member dialog',
  description:
    'Two sources at once: the directory, searched by name or email, and the identities not already a member. Each row adds itself; the search and both mutations are faked here with a short timer.',
};

const directory: PersonRef[] = [
  { id: 'u1', name: 'Dana Okafor', email: 'dana@example.com', photoUrl: null, status: 'active' },
  { id: 'u2', name: 'Priya Raman', email: 'priya@example.com', photoUrl: null, status: 'active' },
];

export default function AddGroupMemberDialogStory() {
  const [open, setOpen] = useState(false);
  const [identities, setIdentities] = useState([
    { id: 'i1', name: 'terraform-runner' },
    { id: 'i2', name: 'ci-deploy' },
  ]);

  return (
    <Example label="Open it">
      <Button onClick={() => setOpen(true)}>Add a member</Button>
      <AddGroupMemberDialog
        isOpen={open}
        onOpenChange={setOpen}
        identities={identities}
        onSearchUsers={(query) =>
          new Promise((resolve) =>
            setTimeout(
              () =>
                resolve(
                  directory.filter((u) => u.name.toLowerCase().includes(query.toLowerCase())),
                ),
              400,
            ),
          )
        }
        onAddUser={() => new Promise((resolve) => setTimeout(resolve, 400))}
        onAddIdentity={(id) =>
          new Promise<void>((resolve) =>
            setTimeout(() => {
              setIdentities((current) => current.filter((i) => i.id !== id));
              resolve();
            }, 400),
          )
        }
      />
    </Example>
  );
}
