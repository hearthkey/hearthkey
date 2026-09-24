import { PlusIcon } from 'lucide-react';
import { Button } from '@/components/primitive';
import { Example, Row, Stack } from '../gallery/helpers';

export const story = {
  name: 'Button',
  description:
    'Five variants and four sizes. Outline is the default; primary is the one action a page wants; danger asks before it does anything; ghost and ghost-muted sit inside rows and toolbars. A pending button keeps its width and shows a spinner in place of its label.',
};

const variants = ['primary', 'outline', 'ghost', 'ghost-muted', 'danger'] as const;
const sizes = ['xs', 'sm', 'md', 'lg'] as const;

export default function ButtonStory() {
  return (
    <>
      <Example label="Variants">
        <Row>
          {variants.map((v) => (
            <Button key={v} variant={v}>
              {v}
            </Button>
          ))}
        </Row>
      </Example>
      <Example label="Sizes" note="xs is for a table row, lg for the auth screens.">
        <Row>
          {sizes.map((s) => (
            <Button key={s} size={s} variant="primary">
              <PlusIcon />
              New secret
            </Button>
          ))}
        </Row>
      </Example>
      <Example label="States">
        <Row>
          <Button variant="primary" isPending>
            Save
          </Button>
          <Button isPending>Rotate secret</Button>
          <Button variant="primary" isDisabled>
            Save
          </Button>
          <Button variant="danger" isDisabled>
            Delete
          </Button>
        </Row>
      </Example>
      <Example label="Full width" note="isFullWidth, for a form's submit.">
        <Stack className="max-w-sm">
          <Button variant="primary" size="lg" isFullWidth>
            Sign in
          </Button>
        </Stack>
      </Example>
      <Example label="Rendered as a link" note={<code>render={'{<a href … />}'}</code>}>
        <Row>
          <Button render={<a href="#/buttons/button" />}>A link that looks like a button</Button>
          <Button variant="ghost" render={<a href="#/buttons/button" />}>
            Quietly
          </Button>
        </Row>
      </Example>
    </>
  );
}
