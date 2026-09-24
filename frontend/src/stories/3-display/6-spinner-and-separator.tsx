import { Separator, Spinner } from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Spinner and separator',
  description: 'The waiting ring in four sizes, and the rule between things.',
};

export default function SpinnerAndSeparatorStory() {
  return (
    <>
      <Example label="Spinner" note="xs lives inside a pending button; lg is a page loader.">
        <Row className="gap-6">
          <Spinner size="xs" />
          <Spinner size="sm" />
          <Spinner size="md" />
          <Spinner size="lg" className="text-accent" />
        </Row>
      </Example>
      <Example label="Separator">
        <div className="space-y-3">
          <p className="text-sm">Above</p>
          <Separator />
          <div className="flex h-6 items-center gap-3 text-sm">
            <span>Left</span>
            <Separator orientation="vertical" />
            <span>Right</span>
          </div>
        </div>
      </Example>
    </>
  );
}
