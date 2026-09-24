import { useState } from 'react';
import { Button } from '@/components/primitive';
import { GroupFormDialog } from '@/components/platform';
import type { GroupFormValues } from '@/components/platform';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Group form dialog',
  description:
    'Name, slug and description for a new group, or for editing one: the slug fills in from the name until it is edited by hand. The caller owns the mutation, so the dialog only knows isPending and error.',
};

function Demo({
  label,
  group,
  fails = false,
}: {
  label: string;
  group?: GroupFormValues;
  fails?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  return (
    <>
      <Button onClick={() => setOpen(true)}>{label}</Button>
      <GroupFormDialog
        isOpen={open}
        onOpenChange={(o) => {
          setOpen(o);
          if (!o) setError(null);
        }}
        group={group}
        isPending={pending}
        error={error}
        onSubmit={() => {
          setPending(true);
          setError(null);
          setTimeout(() => {
            setPending(false);
            if (fails) setError(new Error('A group with that slug already exists.'));
            else setOpen(false);
          }, 800);
        }}
      />
    </>
  );
}

export default function GroupFormDialogStory() {
  return (
    <Example label="Open one" note="each takes under a second to finish.">
      <Row>
        <Demo label="New group" />
        <Demo
          label="Edit group"
          group={{
            name: 'Platform',
            slug: 'platform',
            description: 'Everyone who runs shared infrastructure.',
          }}
        />
        <Demo label="New group, fails" fails />
      </Row>
    </Example>
  );
}
