import { Avatar } from '@/components/primitive'
import { Example, Row } from '../gallery/helpers'

export const story = {
  name: 'Avatar',
  description: 'Initials on the ember, from a display name or an email. Three sizes.',
}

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
      <Example label="Sizes">
        <Row>
          <Avatar name="Erin S" size="sm" />
          <Avatar name="Erin S" size="md" />
          <Avatar name="Erin S" size="lg" />
        </Row>
      </Example>
    </>
  )
}
