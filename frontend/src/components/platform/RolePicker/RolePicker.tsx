import { CheckIcon } from 'lucide-react';
import { Badge, Button, FieldDescription } from '@/components/primitive';
import type { ProjectRole } from '@/lib/api';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';
import { roleDisplayName } from '../RoleChips';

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
  className?: string;
};

/**
 * Which roles to give. Several can be chosen: a membership's rules are the
 * union of its roles, and forbid wins across the lot.
 */
function RolePicker({
  roles,
  value,
  onChange,
  held = [],
  locked = [],
  className,
}: RolePickerProps) {
  const offered = roles.filter((r) => !r.hidden || held.includes(r.slug));
  const hiddenHeld = offered.some((r) => r.hidden);
  const toggle = (slug: string) =>
    onChange(value.includes(slug) ? value.filter((s) => s !== slug) : [...value, slug]);

  return (
    <div data-slot="role-picker" className={cn('space-y-2', className)}>
      <div className="flex flex-wrap gap-2">
        {offered.map((role) => {
          const chosen = value.includes(role.slug);
          return (
            <Button
              key={role.slug}
              size="sm"
              variant={chosen ? 'primary' : 'outline'}
              aria-pressed={chosen}
              isDisabled={locked.includes(role.slug)}
              onClick={() => toggle(role.slug)}
            >
              {chosen ? <CheckIcon /> : null}
              <bdi>{roleDisplayName(role.slug, roles)}</bdi>
              {role.hidden ? <Badge variant="shaded">{m.access_role_hidden_mark()}</Badge> : null}
            </Button>
          );
        })}
      </div>
      {hiddenHeld ? <FieldDescription>{m.access_hidden_role_note()}</FieldDescription> : null}
    </div>
  );
}

export { RolePicker };
export type { RolePickerProps };
