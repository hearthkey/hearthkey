import { useState } from 'react';
import {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  Field,
  FieldLabel,
} from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Combobox',
  description:
    'A field to type into that offers a list to pick from, shaped like an Input. One choice fills the field; with multiple, each choice is a chip beside it, removed by its button or by Backspace in an empty field.',
};

const environments = ['Development', 'Staging', 'Production', 'Preview', 'Disaster recovery'];

export default function ComboboxStory() {
  const [one, setOne] = useState<string | null>('Staging');
  const [several, setSeveral] = useState<string[]>(['Development', 'Production']);
  return (
    <div className="space-y-6">
      <Example label="One choice">
        <Row className="items-end">
          <Field className="w-64">
            <FieldLabel htmlFor="story-combobox-one">Environment</FieldLabel>
            <Combobox items={environments} value={one} onValueChange={setOne}>
              <ComboboxInput id="story-combobox-one" />
              <ComboboxContent>
                <ComboboxEmpty>Nothing matches that.</ComboboxEmpty>
                <ComboboxList>
                  {(item: string) => (
                    <ComboboxItem key={item} value={item}>
                      {item}
                    </ComboboxItem>
                  )}
                </ComboboxList>
              </ComboboxContent>
            </Combobox>
          </Field>
        </Row>
      </Example>
      <Example label="Several, as chips">
        <Field className="w-80">
          <FieldLabel htmlFor="story-combobox-several">Environments</FieldLabel>
          <Combobox multiple items={environments} value={several} onValueChange={setSeveral}>
            <ComboboxChips inputProps={{ id: 'story-combobox-several' }}>
              {several.map((item) => (
                <ComboboxChip key={item} removeLabel={`Remove ${item}`}>
                  {item}
                </ComboboxChip>
              ))}
            </ComboboxChips>
            <ComboboxContent>
              <ComboboxEmpty>Nothing matches that.</ComboboxEmpty>
              <ComboboxList>
                {(item: string) => (
                  <ComboboxItem key={item} value={item}>
                    {item}
                  </ComboboxItem>
                )}
              </ComboboxList>
            </ComboboxContent>
          </Combobox>
        </Field>
      </Example>
    </div>
  );
}
