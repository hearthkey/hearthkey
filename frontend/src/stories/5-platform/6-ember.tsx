import { Ember } from '@/components/platform';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Ember',
  description:
    'The hearth mark: the Hearthkey key, solid brand orange or the ember gradient. It glows only while waiting on a person, as on the CLI authorization screen.',
};

export default function EmberStory() {
  return (
    <>
      <Example label="Sizes" note="solid brand orange, the default.">
        <Row className="gap-6">
          <Ember />
          <Ember size="lg" />
        </Row>
      </Example>
      <Example label="Gradient" note="the ember gradient from the brand assets.">
        <Row className="gap-6">
          <Ember variant="gradient" />
          <Ember variant="gradient" size="lg" />
        </Row>
      </Example>
      <Example label="Waiting" note="glow, breathing slowly unless motion is reduced.">
        <div className="flex h-24 items-center justify-center">
          <Ember size="lg" glow />
        </div>
      </Example>
    </>
  );
}
