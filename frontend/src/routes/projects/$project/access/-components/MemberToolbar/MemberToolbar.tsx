import type { ReactNode } from 'react';
import { ChevronDownIcon } from 'lucide-react';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  Input,
  buttonVariants,
} from '@/components/primitive';
import { roleDisplayName } from '@/components/platform';
import type { ProjectRole } from '@/lib/api';
import { m } from '@/paraglide/messages';

/**
 * A tab's controls row: its search field, its role filter and, at the end, the
 * tab's own primary action.
 */
export function MemberToolbar({
  searchLabel,
  search,
  onSearch,
  roles,
  role,
  onRole,
  children,
}: {
  searchLabel: string;
  search: string;
  onSearch: (search: string) => void;
  roles: ProjectRole[];
  /** A role's slug, or empty for every role. */
  role: string;
  onRole: (role: string) => void;
  children?: ReactNode;
}) {
  const options = [
    { value: '', label: m.access_filter_all_roles() },
    ...roles.map((r) => ({ value: r.slug, label: roleDisplayName(r.slug, roles) })),
  ];
  const current = options.find((o) => o.value === role) ?? options[0];

  return (
    <div className="mb-4 flex flex-wrap items-center gap-3">
      <Input
        type="search"
        value={search}
        onChange={(event) => onSearch(event.target.value)}
        placeholder={searchLabel}
        aria-label={searchLabel}
        className="max-w-56"
      />
      <DropdownMenu>
        <DropdownMenuTrigger className={buttonVariants({ variant: 'outline', size: 'sm' })}>
          <bdi>{current.label}</bdi>
          <ChevronDownIcon className="size-3.5" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          {options.map((o) => (
            <DropdownMenuItem
              key={o.value}
              role="menuitemradio"
              aria-checked={o.value === role}
              onClick={() => onRole(o.value)}
            >
              <bdi>{o.label}</bdi>
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      {children ? <div className="ms-auto">{children}</div> : null}
    </div>
  );
}
