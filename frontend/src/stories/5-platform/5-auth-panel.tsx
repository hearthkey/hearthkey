import { Button, Field, FieldError, FieldGroup, FieldLabel, Input } from '@/components/primitive'
import { AuthPanel, Ember } from '@/components/platform'
import { Example } from '../gallery/helpers'

export const story = {
  name: 'Auth panel',
  description:
    'The focused screens: setup, sign in, CLI authorization. A narrow column with a title, an intro and the form, under the bare header with the mark.',
}

export default function AuthPanelStory() {
  return (
    <Example label="Sign in" className="p-0">
      <div className="flex min-h-[28rem] flex-col bg-page">
        <header className="px-6 py-4">
          <span className="flex items-center gap-2 font-semibold tracking-tight">
            <Ember />
            Hearthkey
          </span>
        </header>
        <main className="mx-auto w-full max-w-5xl flex-1 px-6 pb-8">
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
        </main>
      </div>
    </Example>
  )
}
