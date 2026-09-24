import { useState } from 'react';
import { Button } from '@/components/primitive';
import { RecoveryCodesDialog } from '@/components/platform';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Recovery codes dialog',
  description:
    'The ten codes, shown once. The backdrop does not dismiss it and Done waits for the checkbox; closing any other way asks first, because the codes do not come back. Copy, Download and Print all build their file in the browser.',
};

const codes = [
  'f7k2-m9qx-c4vd-8rtp',
  'h3wn-5zbe-q8yj-2kac',
  '9dpv-x6mt-r2gf-7shl',
  'b4ce-n8ku-w5za-3jqy',
  't6rj-2fhx-k9pm-4vwd',
  'm8ya-7gqs-e3nb-5tzc',
  'q2lx-9vdk-h6wf-8cmr',
  'z5tb-4jen-p7ug-2ayk',
  'w9gs-3kfa-y4xc-6dhn',
  'c7mq-8rpz-j2vt-5bwe',
];

export default function RecoveryCodesDialogStory() {
  // The codes live in this component's state and nowhere else, which is
  // exactly how the account page holds them.
  const [shown, setShown] = useState<string[] | null>(null);
  return (
    <Example label="Open it" note="try Escape and the close button without ticking the box.">
      <Row>
        <Button variant="primary" onClick={() => setShown(codes)}>
          Show recovery codes
        </Button>
        <RecoveryCodesDialog codes={shown} onDone={() => setShown(null)} />
      </Row>
    </Example>
  );
}
