import { useState } from 'react';
import {
  Button,
  Field,
  FieldLabel,
  Input,
  Sheet,
  SheetBody,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from '@/components/primitive';
import { CopyBox, KeyName } from '@/components/platform';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Sheet',
  description:
    'A panel from an edge, for editing beside the page. side is start, end (the default), top or bottom: start and end follow the reading direction, so the panel is on the correct edge in both. Header, body and footer stack; the body scrolls. isDismissable={false} on the root removes the close button and ignores Escape and outside clicks, for a client secret that must be acknowledged. initialFocus="panel" keeps focus off the first field.',
};

function Credentials() {
  const [open, setOpen] = useState(false);
  return (
    <Sheet open={open} onOpenChange={setOpen} isDismissable={false}>
      <SheetTrigger render={<Button variant="primary" />}>Not dismissable</SheetTrigger>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>deploy-bot is ready</SheetTitle>
          <SheetDescription>
            Copy the client secret now. It is shown only this once; the server keeps a hash.
          </SheetDescription>
        </SheetHeader>
        <SheetBody className="space-y-5">
          <CopyBox label="Client id" value="97264f6c-8c1b-4324-8444-9a7d295dfe2d" />
          <CopyBox label="Client secret" value="33lbD3OygpKyneH2IV9JI-XRpaN08XlZ9RJ8fC5WKJc" />
          <Button variant="primary" onClick={() => setOpen(false)}>
            I have saved it
          </Button>
        </SheetBody>
      </SheetContent>
    </Sheet>
  );
}

export default function SheetStory() {
  return (
    <Example label="Open one">
      <Row>
        <Sheet>
          <SheetTrigger render={<Button />}>Edit a secret</SheetTrigger>
          <SheetContent initialFocus="panel">
            <SheetHeader>
              <SheetTitle>
                <KeyName name="app/DATABASE_URL" />
              </SheetTitle>
            </SheetHeader>
            <SheetBody>
              <Field>
                <FieldLabel htmlFor="s-comment" hint="optional">
                  Comment
                </FieldLabel>
                <Input id="s-comment" defaultValue="seed" />
              </Field>
            </SheetBody>
            <SheetFooter>
              <Button variant="primary">Save</Button>
              <Button variant="ghost">Cancel</Button>
            </SheetFooter>
          </SheetContent>
        </Sheet>
        <Sheet>
          <SheetTrigger render={<Button />}>From the start</SheetTrigger>
          <SheetContent side="start">
            <SheetHeader>
              <SheetTitle>Start</SheetTitle>
            </SheetHeader>
            <SheetBody className="text-sm text-accent">side="start"</SheetBody>
          </SheetContent>
        </Sheet>
        <Sheet>
          <SheetTrigger render={<Button />}>From the bottom</SheetTrigger>
          <SheetContent side="bottom">
            <SheetHeader>
              <SheetTitle>Bottom</SheetTitle>
            </SheetHeader>
            <SheetBody className="text-sm text-accent">side="bottom"</SheetBody>
          </SheetContent>
        </Sheet>
        <Credentials />
      </Row>
    </Example>
  );
}
