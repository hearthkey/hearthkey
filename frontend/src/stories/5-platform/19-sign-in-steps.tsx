import { useEffect, useState } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { EnrollmentPanel, SecondStepPanel } from '@/components/platform';
import type { MfaEnrollmentRequired, MfaRequired } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Sign-in steps',
  description:
    "The two panels /login and the invitation page share: the second step, opened on the strongest method the account has, with the others a switch away; and the set-up a server that requires two-step verification asks for inside the sign-in. The code that works here is 492031; anything else counts down, and the challenge burns at zero. The passkey prompt is left out of these frames because it opens the browser's own sheet by itself.",
};

/**
 * The gallery has no server, so this story answers the second-step routes
 * itself while it is on screen. Nothing here reaches the network.
 */
function useFakeServer() {
  useEffect(() => {
    let attemptsLeft = 3;
    const real = window.fetch;
    window.fetch = async (input, init) => {
      const url = String(typeof input === 'string' ? input : (input as Request).url);
      if (!url.includes('/api/v1/auth/mfa')) return real(input, init);
      await new Promise((done) => setTimeout(done, 500));
      const body = init?.body ? (JSON.parse(String(init.body)) as { code?: string }) : {};
      if (url.endsWith('/enroll/totp')) {
        return Response.json({
          secret: 'JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E',
          otpauthUri:
            'otpauth://totp/Hearthkey:erik%40example.com?secret=JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E&issuer=Hearthkey',
        });
      }
      if (body.code !== '492031') {
        attemptsLeft = Math.max(0, attemptsLeft - 1);
        return Response.json(
          {
            error: {
              code: url.includes('recovery') ? 'recovery_code_invalid' : 'mfa_code_invalid',
              message: 'wrong',
              params: { attemptsLeft },
            },
          },
          { status: 400 },
        );
      }
      const session = { expiresAt: new Date().toISOString(), user: { email: 'erik@example.com' } };
      return Response.json(
        url.includes('enroll')
          ? { ...session, recoveryCodes: Array.from({ length: 10 }, (_, i) => `code-${i}`) }
          : session,
      );
    };
    return () => {
      window.fetch = real;
    };
  }, []);
}

const second: MfaRequired = {
  mfaRequired: true,
  mfaToken: 'hkm_story',
  methods: ['totp', 'recovery'],
  expiresIn: 300,
};

const enrolment: MfaEnrollmentRequired = {
  mfaEnrollmentRequired: true,
  mfaToken: 'hkm_story',
  methods: ['totp'],
  expiresIn: 300,
};

export default function SignInStepsStory() {
  useFakeServer();
  const [client] = useState(() => new QueryClient());
  const [state, setState] = useState('nothing yet');
  return (
    <QueryClientProvider client={client}>
      <Example label="Second step" className="pt-0" note={state}>
        <SecondStepPanel
          challenge={second}
          email="erik@example.com"
          onRestart={(message) => setState(message ?? 'back to the first step')}
          onSignedIn={(done) => setState(`signed in with ${done.method}`)}
        />
      </Example>
      <Example label="Required set-up" className="pt-0">
        <EnrollmentPanel
          challenge={enrolment}
          onRestart={(message) => setState(message ?? 'back to the first step')}
          onSignedIn={() => setState('signed in, codes saved')}
        />
      </Example>
    </QueryClientProvider>
  );
}
