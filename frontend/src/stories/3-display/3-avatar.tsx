import { IdCardIcon } from 'lucide-react';
import { Avatar } from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Avatar',
  description:
    'Initials on the ember, from a display name or an email, or a photo when the person has one. Three sizes, and a square shape with an icon in place of initials for a machine identity.',
};

const photo =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 40 40'%3E%3Crect width='40' height='40' fill='%23c9b8a4'/%3E%3Ccircle cx='20' cy='16' r='7' fill='%23e6c9ae'/%3E%3Cpath d='M6 40c1-11 6-16 14-16s13 5 14 16z' fill='%2344515e'/%3E%3C/svg%3E";

export default function AvatarStory() {
  return (
    <>
      <Example label="From a name or an email">
        <Row>
          <Avatar name="Erin Steinkerchner" />
          <Avatar name="esteink@example.com" />
          <Avatar name="admin" />
          <Avatar name="" />
        </Row>
      </Example>
      <Example label="With a photo" note="photoUrl null draws initials, as it always has.">
        <Row>
          <Avatar name="Erin Steinkerchner" photoUrl={photo} size="sm" />
          <Avatar name="Erin Steinkerchner" photoUrl={photo} size="md" />
          <Avatar name="Erin Steinkerchner" photoUrl={photo} size="lg" />
          <Avatar name="Erin Steinkerchner" photoUrl={null} size="md" />
        </Row>
      </Example>
      <Example
        label="A photo that is gone"
        note="the URL 404s, so the initials come back rather than a broken image."
      >
        <Row>
          <Avatar name="Erin Steinkerchner" photoUrl="/stories/no-such-photo.jpg" size="lg" />
        </Row>
      </Example>
      <Example label="Sizes">
        <Row>
          <Avatar name="Erin S" size="sm" />
          <Avatar name="Erin S" size="md" />
          <Avatar name="Erin S" size="lg" />
        </Row>
      </Example>
      <Example label="Shape" note="square, with an icon child, for a machine identity">
        <Row>
          <Avatar name="Erin S" shape="circle" />
          <Avatar name="terraform-runner" shape="square">
            <IdCardIcon className="size-3.5" />
          </Avatar>
        </Row>
      </Example>
    </>
  );
}
