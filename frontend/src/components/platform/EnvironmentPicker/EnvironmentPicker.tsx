import {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxItem,
  ComboboxList,
} from '@/components/primitive';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

type EnvironmentPickerProps = {
  /** The environments offered, in the project's order. */
  environments: { slug: string; name: string }[];
  /** The slugs currently chosen, in the project's order. */
  value: string[];
  onChange: (slugs: string[]) => void;
  /** The field's id, for the label that names it. */
  id?: string;
  isDisabled?: boolean;
  className?: string;
};

/**
 * Which environments, several at once, shown as chips. Whatever order they are
 * picked in, `onChange` hands them back in the order `environments` gives.
 */
function EnvironmentPicker({
  environments,
  value,
  onChange,
  id,
  isDisabled,
  className,
}: EnvironmentPickerProps) {
  const name = (slug: string) => environments.find((e) => e.slug === slug)?.name ?? slug;
  return (
    <div data-slot="environment-picker" className={cn(className)}>
      <Combobox
        multiple
        items={environments.map((e) => e.slug)}
        value={value}
        onValueChange={(next: string[]) =>
          onChange(environments.map((e) => e.slug).filter((s) => next.includes(s)))
        }
        itemToStringLabel={name}
        filter={(slug: string, query: string) => {
          const q = query.trim().toLocaleLowerCase();
          return !q || name(slug).toLocaleLowerCase().includes(q) || slug.includes(q);
        }}
        disabled={isDisabled}
      >
        <ComboboxChips
          isDisabled={isDisabled}
          inputProps={{
            id,
            placeholder: value.length === 0 ? m.secrets_env_pick_placeholder() : undefined,
          }}
        >
          {value.map((slug) => (
            <ComboboxChip
              key={slug}
              removeLabel={
                isDisabled ? undefined : m.secrets_env_remove({ environment: name(slug) })
              }
            >
              <bdi className="truncate">{name(slug)}</bdi>
            </ComboboxChip>
          ))}
        </ComboboxChips>
        <ComboboxContent>
          <ComboboxEmpty>{m.secrets_env_pick_empty()}</ComboboxEmpty>
          <ComboboxList>
            {(slug: string) => (
              <ComboboxItem key={slug} value={slug}>
                <bdi className="truncate">{name(slug)}</bdi>
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
    </div>
  );
}

export { EnvironmentPicker };
export type { EnvironmentPickerProps };
