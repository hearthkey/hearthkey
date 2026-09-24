import { KeyRoundIcon } from 'lucide-react';
import { Button, Field, FieldGroup, FieldLabel, Input } from '@/components/primitive';
import { OrDivider } from '@/components/platform';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Or divider',
  description:
    'A rule with a word in the middle, between one way of proving who you are and another. The step-up dialog puts "or" above the password; the sign-in page puts it above the email, and "another way" above the second step\'s other methods.',
};

export default function OrDividerStory() {
  return (
    <>
      <Example label="Above the fields" note='"or", as sign-in and step-up draw it.'>
        <div className="max-w-sm space-y-5">
          <Button variant="outline" size="lg" isFullWidth>
            <KeyRoundIcon />
            Sign in with a passkey
          </Button>
          <OrDivider label="or" />
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="or-email">Email</FieldLabel>
              <Input id="or-email" type="email" size="lg" placeholder="you@example.com" />
            </Field>
          </FieldGroup>
        </div>
      </Example>
      <Example label="Above the other ways" note='"another way", on the second step.'>
        <div className="max-w-sm space-y-5">
          <Button variant="primary" size="lg" isFullWidth>
            Continue
          </Button>
          <OrDivider label="another way" />
          <Button variant="outline" size="lg" isFullWidth>
            <KeyRoundIcon />
            Use a passkey
          </Button>
        </div>
      </Example>
    </>
  );
}
