import { PrincipalLabel } from '@/components/platform';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Principal label',
  description:
    'A person, a machine identity or a group, as a member list names one: round avatar for a person, with their photo when they have one, square mark for the other two. A disabled person is greyed and marked. No email ever appears here.',
};

const photo =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 40 40'%3E%3Crect width='40' height='40' fill='%23c9b8a4'/%3E%3Ccircle cx='20' cy='16' r='7' fill='%23e6c9ae'/%3E%3Cpath d='M6 40c1-11 6-16 14-16s13 5 14 16z' fill='%2344515e'/%3E%3C/svg%3E";

export default function PrincipalLabelStory() {
  return (
    <Example label="The three kinds">
      <Stack>
        <PrincipalLabel kind="user" name="Sam Whitfield" />
        <PrincipalLabel kind="user" name="Ada Lovelace" photoUrl={photo} />
        <PrincipalLabel kind="user" name="Lee Marchetti" status="disabled" />
        <PrincipalLabel kind="user" name="Dana Okafor" status="invited" />
        <PrincipalLabel kind="identity" name="terraform-runner" />
        <PrincipalLabel kind="group" name="Platform" slug="platform" memberCount={5} />
      </Stack>
    </Example>
  );
}
