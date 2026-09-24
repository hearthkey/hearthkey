import type { ReactNode } from 'react';
import { Button, Field, FieldError, FieldGroup, FieldLabel, Input } from '@/components/primitive';
import { AuthPanel, Ember } from '@/components/platform';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Auth panel',
  description:
    'The focused screens: setup, sign in, CLI authorization. A narrow column with a title, an intro and the form, under the bare header with the mark. The intro takes several paragraphs, as a confirmation or a dead-link screen needs.',
};

function Frame({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-[28rem] flex-col bg-page">
      <header className="px-6 py-4">
        <span className="flex items-center gap-2 font-semibold tracking-tight">
          <Ember />
          Hearthkey
        </span>
      </header>
      <main className="mx-auto w-full max-w-5xl flex-1 px-6 pb-8">{children}</main>
    </div>
  );
}

export default function AuthPanelStory() {
  return (
    <>
      <Example label="Sign in" className="p-0">
        <Frame>
          <AuthPanel title="Sign in" intro="Use the email and password you set up Hearthkey with.">
            <form className="space-y-5" onSubmit={(e) => e.preventDefault()}>
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="a-email">Email</FieldLabel>
                  <Input id="a-email" type="email" size="lg" autoComplete="username" />
                </Field>
                <Field>
                  <FieldLabel htmlFor="a-password">Password</FieldLabel>
                  <Input
                    id="a-password"
                    type="password"
                    size="lg"
                    autoComplete="current-password"
                  />
                </Field>
                <FieldError>That email and password do not match.</FieldError>
              </FieldGroup>
              <Button type="submit" variant="primary" size="lg" isFullWidth>
                Sign in
              </Button>
            </form>
          </AuthPanel>
        </Frame>
      </Example>
      <Example
        label="Multi-paragraph intro, no form"
        className="p-0"
        note="A confirmation or a dead-link screen"
      >
        <Frame>
          <AuthPanel
            title="This link no longer works"
            intro={
              <>
                <p>It may have been used already, replaced by a newer one, or expired.</p>
                <p>Ask whoever sent it for a new one, or an administrator of this server.</p>
              </>
            }
          >
            <Button variant="outline" size="lg" isFullWidth>
              Go to sign in
            </Button>
          </AuthPanel>
        </Frame>
      </Example>
    </>
  );
}
