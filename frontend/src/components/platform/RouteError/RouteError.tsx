import { useState } from 'react';
import type { ReactElement } from 'react';
import { Link, useNavigate, useRouter, useRouterState } from '@tanstack/react-router';
import type { ErrorComponentProps } from '@tanstack/react-router';
import { useMutation } from '@tanstack/react-query';
import { Button, FieldError } from '@/components/primitive';
import { ApiError, describeError, logout } from '@/lib/api';
import { forgetSession } from '@/lib/guard';
import { useSession } from '@/lib/session';
import { m } from '@/paraglide/messages';
import { AuthPanel } from '../AuthPanel';
import { DoorRefusal, doorRefusal } from '../DoorRefusal';
import type { DoorCode } from '../DoorRefusal';

/**
 * The sentence a failed page shows, and the two ways on from it. No router of
 * its own, so the gallery can draw it: the caller passes what Try again does
 * and, for a failure that means the thing is not there, the element the second
 * button renders as.
 */
function ErrorPanel({
  error,
  onRetry,
  isRetrying = false,
  home,
}: {
  error: unknown;
  onRetry: () => void;
  isRetrying?: boolean;
  /** The element the "go home" button renders as; absent unless the code is a 404-class one. */
  home?: ReactElement;
}) {
  return (
    <section data-slot="error-panel" className="space-y-3">
      <FieldError>{describeError(error)}</FieldError>
      <div className="flex flex-wrap items-center gap-2">
        <Button onClick={onRetry} isPending={isRetrying}>
          {m.common_try_again()}
        </Button>
        {home ? (
          <Button variant="ghost" render={home}>
            {m.root_not_found_link()}
          </Button>
        ) : null}
      </div>
    </section>
  );
}

/**
 * The router's `defaultErrorComponent`: what any route shows when its loader
 * or one of its queries fails and it has nothing more specific to say. Without
 * it the library's own unstyled screen appears, outside the shell and in its
 * own hardcoded English.
 *
 * The words come from the error's code through `describeError`, never from the
 * server's message, and Try again re-runs the loaders (`router.invalidate`).
 * Signed in, the shell is already around this, so the sentence sits where the
 * page would have been; signed out there is no shell and it takes the shape of
 * the sign-in screens. A refusal at an organization's door is not a failure to
 * retry, so it is a page of its own that names the organization and offers the
 * fix, signing in again.
 */
function RouteError({ error }: ErrorComponentProps) {
  const door = doorRefusal(error);
  return door ? <DoorPage error={door} /> : <FailedPage error={error} />;
}

function FailedPage({ error }: { error: unknown }) {
  const router = useRouter();
  const session = useSession();
  const [isRetrying, setRetrying] = useState(false);
  // A 404 says the thing asked for is not there, so retrying it is unlikely to
  // help on its own: the way out is somewhere that does exist.
  const home = error instanceof ApiError && error.status === 404 ? <Link to="/" /> : undefined;

  function retry() {
    setRetrying(true);
    void router.invalidate().finally(() => setRetrying(false));
  }

  const panel = <ErrorPanel error={error} onRetry={retry} isRetrying={isRetrying} home={home} />;
  return session ? panel : <AuthPanel title={m.route_error_title()}>{panel}</AuthPanel>;
}

/**
 * An organization's door turned this session away: the page is the refusal,
 * and Sign in again ends this session and comes back to the same address
 * once a new one exists. Signing out forgets the session only once the
 * server revoked it (or says it is already gone), as the account menu does.
 */
function DoorPage({ error }: { error: ApiError & { code: DoorCode } }) {
  const navigate = useNavigate();
  const href = useRouterState({ select: (s) => s.location.href });
  const signIn = useMutation({
    mutationFn: async () => {
      try {
        await logout();
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 401)) throw e;
      }
      forgetSession();
      await navigate({ to: '/login', search: { redirect: href } });
    },
  });
  return (
    <DoorRefusal
      error={error}
      onSignInAgain={() => signIn.mutate()}
      isPending={signIn.isPending}
      failed={signIn.isError}
      securityLink={(s) => (
        <Link className="text-primary underline" to="/account" hash="security">
          {s}
        </Link>
      )}
    />
  );
}

/**
 * The router's `defaultNotFoundComponent`, and the root route's: an address
 * that matches no route, and any `notFound()` a route throws without one of
 * its own.
 */
function RouteNotFound() {
  return (
    <div className="p-8 text-accent">
      {m.root_not_found()}{' '}
      <Link to="/" className="text-primary underline">
        {m.root_not_found_link()}
      </Link>
    </div>
  );
}

export { ErrorPanel, RouteError, RouteNotFound };
