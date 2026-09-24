import { CopyButton, CopyTextButton } from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Copy',
  description:
    'Two ways to put a value on the clipboard. The icon-only one sits beside an id in a table; the worded one goes under a field. Both confirm with a check for a moment.',
};

export default function CopyStory() {
  return (
    <>
      <Example label="Icon only" note="ghost-muted xs by default.">
        <Row>
          <code className="font-mono text-[14px]">97264f6c-8c1b-4324-8444-9a7d295dfe2d</code>
          <CopyButton value="97264f6c-8c1b-4324-8444-9a7d295dfe2d" />
        </Row>
      </Example>
      <Example label="With a word">
        <Row>
          <CopyTextButton value="hunter2" />
          <CopyTextButton value="hunter2" label="Copy all" size="md" />
          <CopyTextButton value="hunter2" variant="ghost" />
        </Row>
      </Example>
    </>
  );
}
