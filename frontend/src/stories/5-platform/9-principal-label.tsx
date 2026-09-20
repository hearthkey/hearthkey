import { PrincipalLabel } from '@/components/platform'
import { Example, Stack } from '../gallery/helpers'

export const story = {
  name: 'Principal label',
  description:
    'A person, a machine identity or a group, as a member list names one: round avatar for a person, square mark for the other two. A disabled person is greyed and marked. No email ever appears here.',
}

export default function PrincipalLabelStory() {
  return (
    <Example label="The three kinds">
      <Stack>
        <PrincipalLabel kind="user" name="Sam Whitfield" />
        <PrincipalLabel kind="user" name="Lee Marchetti" status="disabled" />
        <PrincipalLabel kind="user" name="Dana Okafor" status="invited" />
        <PrincipalLabel kind="identity" name="terraform-runner" />
        <PrincipalLabel kind="group" name="Platform" slug="platform" memberCount={5} />
      </Stack>
    </Example>
  )
}
