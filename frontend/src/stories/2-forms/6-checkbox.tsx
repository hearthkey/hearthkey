import { useState } from 'react';
import { Checkbox } from '@/components/primitive';
import { Example, Row, Stack } from '../gallery/helpers';

export const story = {
  name: 'Checkbox',
  description:
    'A box and its label, as one label element, so the words are part of the target. The chip variant is the pill the role editor ticks a rule’s actions with; both are the same control, so the keyboard, the focus ring and the accessible name do not change with the styling.',
};

export default function CheckboxStory() {
  const [actions, setActions] = useState<string[]>(['describeSecret', 'readValue']);
  const toggle = (action: string, on: boolean) =>
    setActions((held) => (on ? [...held, action] : held.filter((a) => a !== action)));

  return (
    <>
      <Example label="On its own">
        <Stack>
          <Checkbox defaultChecked>Send them the invitation by mail</Checkbox>
          <Checkbox>Remember this machine</Checkbox>
          <Checkbox isDisabled checked>
            Instance policy, not yours to change
          </Checkbox>
          <Checkbox size="sm">Smaller, for a dense row</Checkbox>
        </Stack>
      </Example>
      <Example label="Chips" note="A rule’s actions, ticked in a row that wraps.">
        <Row>
          {[
            ['describeSecret', 'Describe'],
            ['readValue', 'Read value'],
            ['create', 'Create'],
            ['edit', 'Edit'],
            ['delete', 'Delete'],
          ].map(([id, label]) => (
            <Checkbox
              key={id}
              variant="chip"
              size="sm"
              checked={actions.includes(id)}
              onCheckedChange={(on) => toggle(id, on)}
            >
              {label}
            </Checkbox>
          ))}
        </Row>
      </Example>
      <Example label="Without a label" note="Needs an aria-label; used in a table’s select column.">
        <Checkbox aria-label="Select this row" />
      </Example>
    </>
  );
}
