import { useState } from 'react';
import type { FormEvent } from 'react';
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router';
import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import {
  Button,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  Spinner,
} from '@/components/primitive';
import { AuthPanel } from '@/components/platform';
import { describeError, setup, statusQueryOptions } from '@/lib/api';
import { safeRedirect, restoreSession, startSession } from '@/lib/guard';
import { getSession } from '@/lib/session';
import { m } from '@/paraglide/messages';

/** Creates the admin account on a fresh server; goes away once one exists. */
export const Route = createFileRoute('/setup')({
  // The key is always returned, as undefined when unsafe: a child's validated
  // search is merged over the parent's raw one, so leaving it out would keep
  // the unsafe value.
  validateSearch: (search: Record<string, unknown>): { redirect?: string } => ({
    redirect: safeRedirect(search.redirect),
  }),
  beforeLoad: async ({ context, search }) => {
    await restoreSession();
    if (getSession()) {
      throw redirect({ to: search.redirect ?? '/', replace: true });
    }
    const status = await context.queryClient.ensureQueryData(statusQueryOptions);
    if (!status.setupRequired) {
      throw redirect({ to: '/login', search, replace: true });
    }
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: SetupPage,
});

function SetupPage() {
  const { redirect } = Route.useSearch();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { data: status } = useSuspenseQuery(statusQueryOptions);
  const [email, setEmail] = useState('');
  const [firstName, setFirstName] = useState('');
  const [lastName, setLastName] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [setupToken, setSetupToken] = useState('');
  const create = useMutation({
    mutationFn: setup,
    onSuccess: async () => {
      await startSession();
      queryClient.setQueryData(statusQueryOptions.queryKey, (s) =>
        s ? { ...s, setupRequired: false } : s,
      );
      void navigate({ to: redirect ?? '/', replace: true });
    },
  });
  const mismatch = confirm !== '' && confirm !== password;

  function submit(e: FormEvent) {
    e.preventDefault();
    if (mismatch) return;
    create.mutate({
      email,
      password,
      firstName,
      lastName,
      ...(status.setupTokenRequired ? { setupToken } : {}),
    });
  }

  return (
    <AuthPanel title={m.setup_title()} intro={m.setup_intro()}>
      <form onSubmit={submit}>
        <FieldGroup>
          {status.setupTokenRequired ? (
            <Field>
              <FieldLabel htmlFor="setup-token" hint={m.setup_token_hint()}>
                {m.setup_token()}
              </FieldLabel>
              <Input
                id="setup-token"
                type="text"
                name="setupToken"
                size="lg"
                dir="ltr"
                autoComplete="off"
                spellCheck={false}
                autoFocus
                required
                value={setupToken}
                onChange={(e) => setSetupToken(e.target.value)}
              />
            </Field>
          ) : null}
          <Field>
            <FieldLabel htmlFor="email">{m.setup_email()}</FieldLabel>
            <Input
              id="email"
              type="email"
              name="email"
              size="lg"
              autoComplete="username"
              autoFocus={!status.setupTokenRequired}
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
          <div className="grid grid-cols-2 gap-4">
            <Field>
              <FieldLabel htmlFor="first-name">{m.setup_first_name()}</FieldLabel>
              <Input
                id="first-name"
                type="text"
                name="firstName"
                size="lg"
                autoComplete="given-name"
                required
                value={firstName}
                onChange={(e) => setFirstName(e.target.value)}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="last-name">{m.setup_last_name()}</FieldLabel>
              <Input
                id="last-name"
                type="text"
                name="lastName"
                size="lg"
                autoComplete="family-name"
                required
                value={lastName}
                onChange={(e) => setLastName(e.target.value)}
              />
            </Field>
          </div>
          <Field>
            <FieldLabel htmlFor="password" hint={m.setup_password_hint()}>
              {m.setup_password()}
            </FieldLabel>
            <Input
              id="password"
              type="password"
              name="password"
              size="lg"
              autoComplete="new-password"
              required
              minLength={8}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="confirm">{m.setup_confirm()}</FieldLabel>
            <Input
              id="confirm"
              type="password"
              name="confirm"
              size="lg"
              autoComplete="new-password"
              required
              isError={mismatch}
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
            />
          </Field>
          <FieldError>
            {mismatch
              ? m.setup_password_mismatch()
              : create.isError
                ? describeError(create.error)
                : null}
          </FieldError>
          <Button
            type="submit"
            variant="primary"
            size="lg"
            isFullWidth
            isPending={create.isPending}
            isDisabled={mismatch}
          >
            {m.setup_submit()}
          </Button>
        </FieldGroup>
      </form>
    </AuthPanel>
  );
}
