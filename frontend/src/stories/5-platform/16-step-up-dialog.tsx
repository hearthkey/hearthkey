import { useEffect, useRef, useState } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Button } from '@/components/primitive';
import { StepUpProvider, isStepUpCancelled, useStepUp } from '@/components/platform';
import { ApiError } from '@/lib/api';
import { Example, Row, Stack } from '../gallery/helpers';

export const story = {
  name: 'Step-up dialog',
  description:
    'Raised by any mutation the server refuses with step_up_required; the action runs again by itself once the person has proved who they are. totpRequired adds the code field, and "passkey" among the methods adds the button above the divider. The password here is "hunter2".',
};

/**
 * The gallery has no server, so this story answers `POST /auth/step-up`
 * itself while it is on screen: "hunter2" succeeds, anything else is the
 * server's own 401. Nothing here reaches the network.
 */
function useFakeServer() {
  useEffect(() => {
    const real = window.fetch;
    window.fetch = async (input, init) => {
      const url = String(typeof input === 'string' ? input : (input as Request).url);
      if (!url.includes('/auth/step-up')) return real(input, init);
      await new Promise((done) => setTimeout(done, 600));
      const body = init?.body ? (JSON.parse(String(init.body)) as { password?: string }) : {};
      if (body.password !== 'hunter2') {
        return Response.json(
          { error: { code: 'current_password_incorrect', message: 'wrong' } },
          { status: 401 },
        );
      }
      return Response.json({ steppedUpUntil: new Date().toISOString() });
    };
    return () => {
      window.fetch = real;
    };
  }, []);
}

function Demo({ methods, totpRequired }: { methods: string[]; totpRequired: boolean }) {
  const stepUp = useStepUp();
  const [state, setState] = useState('not run yet');
  const refusals = useRef(0);

  async function action() {
    // The first call is refused, as a route needing step-up would refuse it.
    if (refusals.current++ === 0) {
      throw new ApiError(403, 'step_up_required', 'step up first', { methods, totpRequired });
    }
    return 'done';
  }

  return (
    <Stack>
      <Button
        onClick={() => {
          refusals.current = 0;
          setState('waiting');
          stepUp
            .run('You are about to remove your authenticator app.', action)
            .then(() => setState('the action ran, without being asked for again'))
            .catch((e: unknown) =>
              setState(isStepUpCancelled(e) ? 'cancelled; nothing happened' : 'failed'),
            );
        }}
      >
        Remove authenticator
      </Button>
      <p className="text-sm text-accent">{state}</p>
    </Stack>
  );
}

export default function StepUpDialogStory() {
  useFakeServer();
  const [client] = useState(() => new QueryClient());
  return (
    <QueryClientProvider client={client}>
      <StepUpProvider>
        <Example label="Password only" note="what the server asks for today.">
          <Demo methods={['password']} totpRequired={false} />
        </Example>
        <Example
          label="Password and a code"
          note="totpRequired, for someone with an authenticator."
        >
          <Row>
            <Demo methods={['password']} totpRequired />
          </Row>
        </Example>
        <Example
          label="With a passkey offered"
          note="the button appears only where the browser can do WebAuthn."
        >
          <Demo methods={['passkey', 'password']} totpRequired={false} />
        </Example>
      </StepUpProvider>
    </QueryClientProvider>
  );
}
