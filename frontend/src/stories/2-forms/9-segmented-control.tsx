import { useState } from 'react';
import { BanIcon, CheckIcon } from 'lucide-react';
import { SegmentedControl, SegmentedControlItem } from '@/components/primitive';
import { Example, Row, Stack } from '../gallery/helpers';

export const story = {
  name: 'Segmented control',
  description:
    'Two or three choices worth reading at once, side by side rather than behind a menu. It is a radio group underneath: arrow keys move between the choices and it is announced as one control. The tone colours the chosen segment, and an icon carries the same meaning for anyone who cannot use the colour.',
};

export default function SegmentedControlStory() {
  const [effect, setEffect] = useState('allow');
  const [role, setRole] = useState('member');
  return (
    <>
      <Example label="Allow or forbid" note="The role editor’s, with a tone and an icon per side.">
        <Stack>
          <SegmentedControl value={effect} onValueChange={setEffect} aria-label="Effect">
            <SegmentedControlItem value="allow" tone="success">
              <CheckIcon />
              Allow
            </SegmentedControlItem>
            <SegmentedControlItem value="forbid" tone="danger">
              <BanIcon />
              Forbid
            </SegmentedControlItem>
          </SegmentedControl>
          <p className="text-xs text-accent">Chosen: {effect}</p>
        </Stack>
      </Example>
      <Example label="Plain">
        <Row>
          <SegmentedControl value={role} onValueChange={setRole} aria-label="Instance role">
            <SegmentedControlItem value="member">Member</SegmentedControlItem>
            <SegmentedControlItem value="admin">Admin</SegmentedControlItem>
          </SegmentedControl>
        </Row>
      </Example>
      <Example label="Read-only" note="A built-in role’s rules, shown but not editable.">
        <SegmentedControl value="forbid" readOnly aria-label="Effect">
          <SegmentedControlItem value="allow" tone="success">
            <CheckIcon />
            Allow
          </SegmentedControlItem>
          <SegmentedControlItem value="forbid" tone="danger">
            <BanIcon />
            Forbid
          </SegmentedControlItem>
        </SegmentedControl>
      </Example>
    </>
  );
}
