import {
  Field,
  FieldLabel,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/primitive';
import { m } from '@/paraglide/messages';

/** The relative ranges a grant can be given for, as the server words them. */
const durations = [
  { value: '', label: () => m.access_duration_forever() },
  { value: '1h', label: () => m.access_duration_1h() },
  { value: '4h', label: () => m.access_duration_4h() },
  { value: '8h', label: () => m.access_duration_8h() },
  { value: '1d', label: () => m.access_duration_1d() },
  { value: '7d', label: () => m.access_duration_7d() },
  { value: '30d', label: () => m.access_duration_30d() },
];

export function DurationField({
  id,
  value,
  onChange,
  withoutEnd = true,
}: {
  id: string;
  value: string;
  onChange: (value: string) => void;
  /** A temporary grant has to end, so its picker leaves "No end" out. */
  withoutEnd?: boolean;
}) {
  const offered = durations.filter((d) => withoutEnd || d.value !== '');
  return (
    <Field>
      <FieldLabel htmlFor={id}>{m.access_duration_label()}</FieldLabel>
      <Select
        items={offered.map((d) => ({ value: d.value, label: d.label() }))}
        value={value}
        onValueChange={(next) => onChange(next as string)}
      >
        <SelectTrigger id={id}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {offered.map((d) => (
            <SelectItem key={d.value} value={d.value}>
              {d.label()}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </Field>
  );
}
