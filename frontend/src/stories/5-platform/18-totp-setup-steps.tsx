import { useState } from 'react';
import { Button } from '@/components/primitive';
import { TotpSetupSteps } from '@/components/platform';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Authenticator set-up steps',
  description:
    'The two steps of setting up an authenticator: the QR code drawn here from the otpauth:// URI, the key to type by hand, and the six digits the app shows. The account page puts them in a dialog and the required set-up inside signing in puts them in the auth panel, so each caller brings its own title and button.',
};

const setup = {
  secret: 'JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E',
  otpauthUri:
    'otpauth://totp/Hearthkey:erik%40example.com?secret=JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E&issuer=Hearthkey',
};

function Demo({ problem }: { problem?: string }) {
  const [code, setCode] = useState('');
  return (
    <div className="max-w-md space-y-5">
      <TotpSetupSteps
        setup={setup}
        code={code}
        onCodeChange={setCode}
        isError={problem !== undefined}
        problem={problem ?? null}
        id={problem === undefined ? 'story-totp' : 'story-totp-error'}
      />
      <Button variant="primary" size="lg" isFullWidth isDisabled={code.length < 6}>
        Turn on
      </Button>
    </div>
  );
}

export default function TotpSetupStepsStory() {
  return (
    <>
      <Example label="Waiting for the code">
        <Demo />
      </Example>
      <Example label="A wrong code" note="the count down comes from the server's attemptsLeft.">
        <Demo problem="That code is not right. 3 tries left." />
      </Example>
    </>
  );
}
