import { Button } from '@/components/primitive';
import { LicenseNotice, LicenseStateBadge, NeedsLicense } from '@/ee/components/LicenseNotice';
import { Example, Row, Stack } from '@/stories/gallery/helpers';

export const story = {
  name: 'Licence notice',
  description:
    'The banner the organization pages show in grace (with the date it lapses) and once lapsed, with an action for an instance admin; nothing at all while licensed. LicenseStateBadge says the state in a word; NeedsLicense sits beside a control a lapsed licence turns off.',
};

export default function LicenseNoticeStory() {
  return (
    <>
      <Example label="Grace, with the way to the licence page">
        <LicenseNotice
          license={{ state: 'grace', lapsesAt: '2026-10-31T09:00:00.000Z' }}
          action={
            <Button size="sm" variant="outline">
              Open the licence page
            </Button>
          }
        />
      </Example>
      <Example label="Lapsed">
        <LicenseNotice license={{ state: 'lapsed', lapsesAt: null }} />
      </Example>
      <Example label="States" note="licensed and community draw no banner">
        <Stack>
          <Row>
            <LicenseStateBadge state="community" />
            <LicenseStateBadge state="licensed" />
            <LicenseStateBadge state="grace" />
            <LicenseStateBadge state="lapsed" />
          </Row>
          <LicenseNotice license={{ state: 'licensed', lapsesAt: null }} />
        </Stack>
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
