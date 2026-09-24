import { useState } from 'react';
import { Label, Switch } from '@/components/primitive';
import { Example, Row, Stack } from '../gallery/helpers';

export const story = {
  name: 'Switch',
  description: 'An on/off control for a setting that takes effect immediately.',
};

export default function SwitchStory() {
  const [checked, setChecked] = useState(true);
  return (
    <>
      <Example label="States">
        <Row>
          <Switch defaultChecked={false} />
          <Switch defaultChecked />
          <Switch disabled />
          <Switch disabled defaultChecked />
        </Row>
      </Example>
      <Example label="With a label" note="id and htmlFor associate the two, as any field does.">
        <Stack>
          <Row>
            <Switch id="story-switch" checked={checked} onCheckedChange={setChecked} />
            <Label htmlFor="story-switch" className="font-normal text-accent">
              Only show differences
            </Label>
          </Row>
          <Row>
            <Switch id="story-switch-locked" checked disabled />
            <Label htmlFor="story-switch-locked" className="font-normal text-accent">
              Hidden for the whole instance
            </Label>
          </Row>
        </Stack>
      </Example>
    </>
  );
}
