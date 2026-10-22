import { Button } from '@/components/primitive';
import { OrganizationsOffNotice, OrganizationsOffReason } from '@/components/platform';
import { Example, Row } from '@/stories/gallery/helpers';

export const story = {
  name: 'Organizations off',
  description:
    'The banner the organization pages show while organizations are turned off on the instance (HEARTHKEY_ORGANIZATIONS not set): what exists still works and can be removed, nothing new can be added. OrganizationsOffReason sits beside a control that is off for that reason.',
};

export default function OrganizationsOffStory() {
  return (
    <>
      <Example label="The banner">
        <OrganizationsOffNotice />
      </Example>
      <Example label="A control that is off while organizations are turned off">
        <Row>
          <Button variant="primary" isDisabled>
            Invite
          </Button>
          <OrganizationsOffReason />
        </Row>
      </Example>
    </>
  );
}
