import { useState } from 'react'
import {
  Field,
  FieldLabel,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/primitive'
import { Example, Row } from '../gallery/helpers'

export const story = {
  name: 'Select',
  description:
    'A choice from a short list, shaped like an Input so a row of fields lines up. Pass items so the trigger shows the chosen label; a placeholder covers the empty state, and a disabled trigger dims.',
}

const environments = [
  { value: 'dev', label: 'Development' },
  { value: 'staging', label: 'Staging' },
  { value: 'prod', label: 'Production' },
]

const actions = [
  { value: 'describeSecret', label: 'Describe' },
  { value: 'readValue', label: 'Read value' },
  { value: 'create', label: 'Create' },
  { value: 'edit', label: 'Edit' },
  { value: 'delete', label: 'Delete' },
]

export default function SelectStory() {
  const [environment, setEnvironment] = useState<string | null>('prod')
  const [action, setAction] = useState<string | null>(null)
  return (
    <div className="space-y-6">
      <Example label="In a field">
        <Row className="items-end">
          <Field className="w-48">
            <FieldLabel htmlFor="story-env">Environment</FieldLabel>
            <Select
              items={environments}
              value={environment}
              onValueChange={(v) => setEnvironment(v as string | null)}
            >
              <SelectTrigger id="story-env">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {environments.map((e) => (
                  <SelectItem key={e.value} value={e.value}>
                    {e.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Field className="w-48">
            <FieldLabel htmlFor="story-action">Action</FieldLabel>
            <Select items={actions} value={action} onValueChange={(v) => setAction(v as string)}>
              <SelectTrigger id="story-action">
                <SelectValue placeholder="Pick an action" />
              </SelectTrigger>
              <SelectContent>
                {actions.map((a) => (
                  <SelectItem key={a.value} value={a.value}>
                    {a.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
        </Row>
      </Example>
      <Example label="Disabled">
        <Select items={environments} value="dev" disabled>
          <SelectTrigger aria-label="Environment" className="w-48">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {environments.map((e) => (
              <SelectItem key={e.value} value={e.value}>
                {e.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Example>
    </div>
  )
}
