import { useState } from 'react';
import {
  Button,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
  Field,
  FieldGroup,
  FieldLabel,
  Input,
} from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Dialog',
  description:
    'A centred window for a short task. Escape, the backdrop and the corner button all close it. Header, body and footer are plain layout parts; the body scrolls when the content is taller than the viewport.',
};

function Long() {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button />}>Tall content</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Everything about this secret</DialogTitle>
          <DialogDescription>The body scrolls; the header and footer stay.</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-3 text-sm">
          {Array.from({ length: 30 }, (_, i) => (
            <p key={i}>Version {30 - i}: changed by admin.</p>
          ))}
        </DialogBody>
        <DialogFooter>
          <Button variant="primary" onClick={() => setOpen(false)}>
            Done
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export default function DialogStory() {
  return (
    <Example label="Open one">
      <Row>
        <Dialog>
          <DialogTrigger render={<Button variant="primary" />}>Change password</DialogTrigger>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Change password</DialogTitle>
              <DialogDescription>
                Changing it signs out your other sessions; this one stays.
              </DialogDescription>
            </DialogHeader>
            <form className="contents" onSubmit={(e) => e.preventDefault()}>
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="d-current">Current password</FieldLabel>
                  <Input id="d-current" type="password" autoComplete="current-password" />
                </Field>
                <Field>
                  <FieldLabel htmlFor="d-new">New password</FieldLabel>
                  <Input id="d-new" type="password" autoComplete="new-password" />
                </Field>
              </FieldGroup>
              <DialogFooter>
                <Button variant="ghost">Cancel</Button>
                <Button type="submit" variant="primary">
                  Change password
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>
        <Dialog>
          <DialogTrigger render={<Button />}>Without a close button</DialogTrigger>
          <DialogContent showCloseButton={false}>
            <DialogHeader>
              <DialogTitle>Server status</DialogTitle>
            </DialogHeader>
            <p className="text-sm text-accent">Escape and the backdrop still close it.</p>
          </DialogContent>
        </Dialog>
        <Long />
      </Row>
    </Example>
  );
}
