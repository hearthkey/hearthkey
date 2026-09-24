import { useState } from 'react';
import type { FormEvent } from 'react';
import { createFileRoute, Link } from '@tanstack/react-router';
import { useMutation } from '@tanstack/react-query';
import { Button, Field, FieldError, FieldGroup, FieldLabel, Input } from '@/components/primitive';
import { AuthPanel } from '@/components/platform';
import { describeError } from '@/lib/api';
import { forgotPassword } from '@/lib/api/invitations';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

export const Route = createFileRoute('/forgot-password')({
  component: ForgotPasswordPage,
});

const emphasis = (s: string) => <span className="font-medium text-foreground">{s}</span>;

function ForgotPasswordPage() {
  const [email, setEmail] = useState('');
  const send = useMutation({ mutationFn: () => forgotPassword(email) });

  if (send.isSuccess) {
    return (
      <AuthPanel
        title={m.forgot_password_sent_title()}
        intro={
          <>
            <p>
              <Rich text={m.forgot_password_sent_intro({ email })} tags={{ email: emphasis }} />
            </p>
            <p>{m.forgot_password_sent_mfa_note()}</p>
          </>
        }
      >
        <Button render={<Link to="/login" />} variant="outline" size="lg" isFullWidth>
          {m.forgot_password_back()}
        </Button>
      </AuthPanel>
    );
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    send.mutate();
  }

  return (
    <AuthPanel title={m.forgot_password_title()} intro={m.forgot_password_intro()}>
      <form onSubmit={submit}>
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="email">{m.forgot_password_email()}</FieldLabel>
            <Input
              id="email"
              type="email"
              name="email"
              size="lg"
              autoComplete="username"
              autoFocus
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
          <FieldError>{send.isError ? describeError(send.error) : null}</FieldError>
          <Button type="submit" variant="primary" size="lg" isFullWidth isPending={send.isPending}>
            {m.forgot_password_submit()}
          </Button>
        </FieldGroup>
      </form>
    </AuthPanel>
  );
}
