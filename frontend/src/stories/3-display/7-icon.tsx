import { ChevronRightIcon, KeyRoundIcon } from 'lucide-react';
import { Icon } from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Icon',
  description:
    'A lucide drawing with one question attached: does it point somewhere? An icon that means forward, back, next or expand takes mirrors and is flipped where the page reads right to left; an icon that depicts an object — a key, a lock, a door — keeps its drawing and takes nothing. Both panels below are the same markup; only the dir around them differs.',
};

function Pair() {
  return (
    <Row className="gap-8">
      <span className="inline-flex items-center gap-2 text-[15px]">
        <Icon icon={ChevronRightIcon} mirrors className="size-4 text-accent" />
        points, so it mirrors
      </span>
      <span className="inline-flex items-center gap-2 text-[15px]">
        <Icon icon={KeyRoundIcon} className="size-4 text-accent" />a key, so it does not
      </span>
    </Row>
  );
}

export default function IconStory() {
  return (
    <>
      <Example label="Left to right" note={<code>dir=&quot;ltr&quot;</code>}>
        <div dir="ltr">
          <Pair />
        </div>
      </Example>
      <Example label="Right to left" note={<code>dir=&quot;rtl&quot;</code>}>
        <div dir="rtl">
          <Pair />
        </div>
      </Example>
    </>
  );
}
