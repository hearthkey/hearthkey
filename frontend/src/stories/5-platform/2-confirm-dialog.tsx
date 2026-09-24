import { useState } from 'react';
import { Button } from '@/components/primitive';
import { ConfirmDialog } from '@/components/platform';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Confirm dialog',
  description:
    'The yes-or-no question before something that cannot be undone, wired the way pages use it: it stays open while pending and shows the error in place when the work fails.',
};

function Demo({
  label,
  variant,
  fails = false,
  confirmationValue,
}: {
  label: string;
  variant?: 'danger' | 'primary';
  fails?: boolean;
  confirmationValue?: string;
}) {
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  return (
    <>
      <Button variant={variant === 'primary' ? 'outline' : 'danger'} onClick={() => setOpen(true)}>
        {label}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onOpenChange={(o) => {
          setOpen(o);
          if (!o) setError(null);
        }}
        title={variant === 'primary' ? 'Rotate the secret for deploy-bot?' : 'Delete deploy-bot?'}
        description="Its tokens stop working at once. Anything deploying with it will fail."
        confirmLabel={variant === 'primary' ? 'Rotate secret' : 'Delete identity'}
        confirmationValue={confirmationValue}
        variant={variant}
        isPending={pending}
        error={error}
        onConfirm={() => {
          setPending(true);
          setError(null);
          setTimeout(() => {
            setPending(false);
            if (fails) setError(new Error('The server did not answer.'));
            else setOpen(false);
          }, 1000);
        }}
      />
    </>
  );
}

export default function ConfirmDialogStory() {
  return (
    <Example label="Open one" note="each takes a second to finish.">
      <Row>
        <Demo label="Delete" />
        <Demo label="Delete, typed" confirmationValue="deploy-bot" />
        <Demo label="Delete, fails" fails />
        <Demo label="Rotate" variant="primary" />
      </Row>
    </Example>
  );
}
