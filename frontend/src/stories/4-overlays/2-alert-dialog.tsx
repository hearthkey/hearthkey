import { useState } from 'react';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogConfirmationField,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
  Button,
} from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Alert dialog',
  description:
    'A question that interrupts. Clicking outside does nothing; Escape counts as Cancel. With confirmationValue the action stays disabled until that text is typed. An action whose handler calls preventDefault keeps the dialog open, for callers that close it themselves when the work is done.',
};

function Slow() {
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  return (
    <AlertDialog
      open={open}
      onOpenChange={(o) => {
        if (!o && pending) return;
        setOpen(o);
      }}
    >
      <AlertDialogTrigger render={<Button variant="danger" />}>Slow action</AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Sign out everywhere?</AlertDialogTitle>
          <AlertDialogDescription>
            The action takes a second and the dialog waits for it.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel isDisabled={pending}>Cancel</AlertDialogCancel>
          <AlertDialogAction
            isPending={pending}
            onClick={(e) => {
              e.preventDefault();
              setPending(true);
              setTimeout(() => {
                setPending(false);
                setOpen(false);
              }, 1200);
            }}
          >
            Sign out everywhere
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export default function AlertDialogStory() {
  return (
    <Example label="Open one">
      <Row>
        <AlertDialog>
          <AlertDialogTrigger render={<Button variant="danger" />}>Delete</AlertDialogTrigger>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Delete app/API_KEY?</AlertDialogTitle>
              <AlertDialogDescription>
                Anything reading it stops getting a value. Its history stays until the key is
                created again.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel>Cancel</AlertDialogCancel>
              <AlertDialogAction>Delete</AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
        <AlertDialog confirmationValue="deploy-bot">
          <AlertDialogTrigger render={<Button variant="danger" />}>
            Typed confirmation
          </AlertDialogTrigger>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Delete deploy-bot?</AlertDialogTitle>
              <AlertDialogDescription>
                Its tokens stop working at once. Anything deploying with it will fail.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogConfirmationField />
            <AlertDialogFooter>
              <AlertDialogCancel>Cancel</AlertDialogCancel>
              <AlertDialogAction>Delete identity</AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
        <AlertDialog>
          <AlertDialogTrigger render={<Button variant="primary" />}>
            Primary action
          </AlertDialogTrigger>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Rotate the secret for deploy-bot?</AlertDialogTitle>
              <AlertDialogDescription>
                The current client secret stops working at once and a new one is shown to you once.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel>Cancel</AlertDialogCancel>
              <AlertDialogAction variant="primary">Rotate secret</AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
        <Slow />
      </Row>
    </Example>
  );
}
