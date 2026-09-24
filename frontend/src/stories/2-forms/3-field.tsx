import {
  Button,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldNotice,
  Input,
} from '@/components/primitive';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Field',
  description:
    'A label, a control, and what goes under it. FieldError and FieldNotice render nothing when empty, so a form can keep them in place. FieldGroup spaces several fields as a form.',
};

export default function FieldStory() {
  return (
    <>
      <Example label="The parts">
        <Field className="max-w-sm">
          <FieldLabel htmlFor="f-key" hint="optional">
            Key
          </FieldLabel>
          <Input id="f-key" isMono placeholder="jellyfin/DB_PASSWORD" />
          <FieldDescription>
            Letters, digits, dots, dashes and underscores, grouped with slashes.
          </FieldDescription>
        </Field>
      </Example>
      <Example label="With an error">
        <Field className="max-w-sm">
          <FieldLabel htmlFor="f-name">Name</FieldLabel>
          <Input id="f-name" isError defaultValue="deploy bot" />
          <FieldError>That name is taken.</FieldError>
        </Field>
      </Example>
      <Example label="With a notice">
        <Field className="max-w-sm">
          <FieldNotice>Password changed. Your other sessions have been signed out.</FieldNotice>
        </Field>
      </Example>
      <Example label="A form" note="FieldGroup, then the buttons.">
        <form className="max-w-sm space-y-5" onSubmit={(e) => e.preventDefault()}>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="f-email">Email</FieldLabel>
              <Input id="f-email" type="email" size="lg" autoComplete="username" />
            </Field>
            <Field>
              <FieldLabel htmlFor="f-password">Password</FieldLabel>
              <Input id="f-password" type="password" size="lg" autoComplete="current-password" />
            </Field>
            <FieldError>{null}</FieldError>
          </FieldGroup>
          <Button type="submit" variant="primary" size="lg" isFullWidth>
            Sign in
          </Button>
        </form>
      </Example>
    </>
  );
}
