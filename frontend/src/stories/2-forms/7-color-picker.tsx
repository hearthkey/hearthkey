import { useState } from 'react';
import { Field, FieldDescription, FieldLabel } from '@/components/primitive';
import { ProjectChip, ProjectColorPicker } from '@/components/platform';
import type { ProjectColor } from '@/lib/api';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Color picker',
  description:
    'One colour from a fixed set as a radio group of swatches: one tab stop, arrow keys to move, each swatch named in a tooltip and the chosen one ringed and checked. Shown as ProjectColorPicker, over the ten project colours, with the ProjectChip it sets.',
};

export default function ColorPickerStory() {
  const [color, setColor] = useState<ProjectColor>('teal');
  return (
    <>
      <Example label="In a field" className="max-w-md">
        <Field>
          <ProjectColorPicker
            label={<FieldLabel id="story-color-label">Color</FieldLabel>}
            aria-labelledby="story-color-label"
            value={color}
            onValueChange={setColor}
          />
          <FieldDescription>
            <span className="inline-flex items-center gap-2">
              <ProjectChip color={color} />
              {color}
            </span>
          </FieldDescription>
        </Field>
      </Example>
      <Example label="Disabled">
        <Row>
          <ProjectColorPicker aria-label="Color" value="orange" disabled />
        </Row>
      </Example>
    </>
  );
}
