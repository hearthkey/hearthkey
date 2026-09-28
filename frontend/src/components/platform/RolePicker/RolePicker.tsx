import {
  Badge,
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxItem,
  ComboboxList,
  FieldDescription,
} from '@/components/primitive';
import type { ProjectRole } from '@/lib/api';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';
import { isHiddenRole, roleDisplayName } from '../RoleChips';

type RolePickerProps = {
  roles: ProjectRole[];
  /** The slugs currently chosen. */
  value: string[];
  onChange: (slugs: string[]) => void;
  /**
   * Slugs the membership already holds. A hidden role among them is offered so
   * it can be kept or taken away; a hidden role it does not hold is left out,
   * because a hidden role cannot be newly assigned.
   */
  held?: string[];
  /**
   * Slugs that cannot be turned off: the last administrator's Admin role, which
   * the server refuses to drop with `last_admin`. Disabled rather than absent,
   * so the reason can be read beside it.
   */
  locked?: string[];
  /** The field's id, for the label that names it. */
  id?: string;
  className?: string;
};

/**
 * Which roles to give. Several can be chosen: a membership's rules are the
 * union of its roles, and forbid wins across the lot. The roles are typed for
 * rather than laid out, so a project with many custom roles still fits.
 */
function RolePicker({
  roles,
  value,
  onChange,
  held = [],
  locked = [],
  id,
  className,
}: RolePickerProps) {
  const offered = roles.filter((r) => !r.hidden || held.includes(r.slug));
  const hiddenHeld = offered.some((r) => r.hidden);
  const name = (slug: string) => roleDisplayName(slug, roles);
  const hiddenMark = (slug: string) =>
    isHiddenRole(slug, roles) ? (
      <Badge variant="shaded">{m.access_role_hidden_mark()}</Badge>
    ) : null;

  return (
    <div data-slot="role-picker" className={cn('space-y-2', className)}>
      <Combobox
        multiple
        items={offered.map((r) => r.slug)}
        value={value}
        // Backspace in an empty field drops the last chip, locked or not, so a
        // locked role is put back.
        onValueChange={(next: string[]) =>
          onChange([...value.filter((s) => locked.includes(s) && !next.includes(s)), ...next])
        }
        itemToStringLabel={name}
        filter={(slug: string, query: string) => {
          const q = query.trim().toLocaleLowerCase();
          return !q || name(slug).toLocaleLowerCase().includes(q) || slug.includes(q);
        }}
      >
        <ComboboxChips
          inputProps={{
            id,
            placeholder: value.length === 0 ? m.access_role_pick_placeholder() : undefined,
          }}
        >
          {value.map((slug) => (
            <ComboboxChip
              key={slug}
              removeLabel={
                locked.includes(slug) ? undefined : m.access_role_remove({ role: name(slug) })
              }
            >
              <bdi className="truncate">{name(slug)}</bdi>
              {hiddenMark(slug)}
            </ComboboxChip>
          ))}
        </ComboboxChips>
        <ComboboxContent>
          <ComboboxEmpty>{m.access_role_pick_empty()}</ComboboxEmpty>
          <ComboboxList>
            {(slug: string) => (
              <ComboboxItem key={slug} value={slug} disabled={locked.includes(slug)}>
                <bdi className="truncate">{name(slug)}</bdi>
                {hiddenMark(slug)}
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
      {hiddenHeld ? <FieldDescription>{m.access_hidden_role_note()}</FieldDescription> : null}
    </div>
  );
}

export { RolePicker };
export type { RolePickerProps };
