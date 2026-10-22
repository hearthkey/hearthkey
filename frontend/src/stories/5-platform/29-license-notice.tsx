import { Button } from '@/components/primitive';
import { LicenseNotice, NeedsLicense } from '@/components/platform';
import { Example, Row } from '@/stories/gallery/helpers';

export const story = {
  name: 'Licence notice',
  description:
    'The banner the organization pages show in grace (with the date it lapses) and once lapsed; nothing at all while licensed. NeedsLicense sits beside a control a lapsed licence turns off.',
};

export default function LicenseNoticeStory() {
  return (
    <>
      <Example label="Grace">
        <LicenseNotice license={{ state: 'grace', lapsesAt: '2026-10-31T09:00:00.000Z' }} />
      </Example>
      <Example label="Lapsed">
        <LicenseNotice license={{ state: 'lapsed', lapsesAt: null }} />
      </Example>
      <Example label="Licensed" note="licensed and community draw no banner">
        <LicenseNotice license={{ state: 'licensed', lapsesAt: null }} />
      </Example>
      <Example label="A control a lapsed licence turns off">
        <Row>
          <Button variant="primary" isDisabled>
            Invite
          </Button>
          <NeedsLicense />
        </Row>
      </Example>
    </>
  );
}
