import { MoreHorizontalIcon } from 'lucide-react';
import {
  Button,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  IconButton,
  TableCell,
} from '@/components/primitive';
import type { Membership } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { memberName } from '../members';
import type { MemberPanel } from '../MemberPanels';

/** The additional privileges a membership carries, as a count. */
export function PrivilegesCell({ membership }: { membership: Membership }) {
  return (
    <TableCell>
      {membership.privilegeCount === 0 ? (
        <span className="text-muted">{m.access_nothing()}</span>
      ) : (
        <span className="tabular-nums">{membership.privilegeCount}</span>
      )}
    </TableCell>
  );
}

/** How a user or an identity holds its access: through which groups, and directly. */
export function ThroughCell({ membership }: { membership: Membership }) {
  const through = [
    ...membership.viaGroups.map((group) => (
      <Rich
        key={group.slug}
        text={m.access_through_group({ slug: group.slug })}
        tags={{ name: (inner) => <span dir="ltr">{inner}</span> }}
      />
    )),
    ...(membership.roles.length > 0 ? [m.access_through_direct()] : []),
  ];

  return (
    <TableCell className="text-label">
      {through.length === 0 ? (
        <span className="text-muted">{m.access_nothing()}</span>
      ) : (
        through.map((part, index) => (
          <span key={index}>
            {index > 0 ? <span className="text-muted"> · </span> : null}
            {part}
          </span>
        ))
      )}
    </TableCell>
  );
}

/**
 * A row's last cell: its menu, or only Remove when every grant it carries has
 * run out, since the row is then a leftover record.
 */
export function ActionsCell({
  membership,
  isLastAdmin,
  mayGrant,
  mayRemove,
  onOpen,
}: {
  membership: Membership;
  isLastAdmin: boolean;
  mayGrant: boolean;
  mayRemove: boolean;
  onOpen: (panel: MemberPanel) => void;
}) {
  const name = memberName(membership);
  const allExpired = membership.roles.length > 0 && membership.roles.every((role) => role.expired);

  return (
    <TableCell variant="action">
      {allExpired && mayRemove ? (
        <Button variant="ghost" size="sm" onClick={() => onOpen({ mode: 'remove', membership })}>
          {m.access_menu_remove()}
        </Button>
      ) : (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <IconButton
                variant="ghost-muted"
                size="sm"
                aria-label={m.access_row_menu({ name })}
                tooltip={m.common_actions()}
              />
            }
          >
            <MoreHorizontalIcon />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {mayGrant ? (
              <>
                <DropdownMenuItem onClick={() => onOpen({ mode: 'roles', membership })}>
                  {m.access_menu_change_roles()}
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => onOpen({ mode: 'grant', membership })}>
                  {m.access_menu_grant_temporarily()}
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => onOpen({ mode: 'privileges', membership })}>
                  {m.access_menu_privileges()}
                </DropdownMenuItem>
              </>
            ) : null}
            <DropdownMenuItem onClick={() => onOpen({ mode: 'effective', membership })}>
              {m.access_menu_effective()}
            </DropdownMenuItem>
            {mayRemove ? (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  variant="danger"
                  isDisabled={isLastAdmin}
                  onClick={() => onOpen({ mode: 'remove', membership })}
                >
                  {m.access_menu_remove()}
                </DropdownMenuItem>
                {isLastAdmin ? (
                  <DropdownMenuLabel>{m.access_last_admin_note()}</DropdownMenuLabel>
                ) : null}
              </>
            ) : null}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </TableCell>
  );
}
