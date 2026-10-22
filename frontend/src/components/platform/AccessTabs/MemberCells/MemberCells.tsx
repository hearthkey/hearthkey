import { Fragment } from 'react';
import type { ReactNode } from 'react';
import { MoreHorizontalIcon } from 'lucide-react';
import {
  Badge,
  Button,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  IconButton,
  TableCell,
  TableRow,
} from '@/components/primitive';
import type { Membership } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { useAccessExtension } from '../extension';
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

const ltr = (inner: string) => <span dir="ltr">{inner}</span>;

/**
 * How a user or an identity holds its access: through which groups (a group
 * that reaches the project through its organization says so), and directly,
 * or, on a row the organization grants, through the organization.
 */
export function ThroughCell({ membership }: { membership: Membership }) {
  const own =
    membership.roles.length === 0
      ? []
      : membership.inherited && membership.organization
        ? [
            <Rich
              key="organization"
              text={m.access_through_organization({
                organization: membership.organization.slug,
              })}
              tags={{ name: ltr }}
            />,
          ]
        : [m.access_through_direct()];
  const through = [
    ...membership.viaGroups.map((group) =>
      group.organization ? (
        <Rich
          key={group.slug}
          text={m.access_through_organization_group({
            organization: group.organization.slug,
            slug: group.slug,
          })}
          tags={{ org: ltr, name: ltr }}
        />
      ) : (
        <Rich
          key={group.slug}
          text={m.access_through_group({ slug: group.slug })}
          tags={{ name: ltr }}
        />
      ),
    ),
    ...own,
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
 * A tab's rows, the ones the project's organization grants after the
 * project's own (the server sends them in that order, on whatever page they
 * fall), headed where they start by the organization they come from.
 */
export function MemberRows({
  items,
  colSpan,
  children,
}: {
  items: Membership[];
  colSpan: number;
  children: (membership: Membership) => ReactNode;
}) {
  return items.map((membership, index) => (
    <Fragment key={membership.id}>
      {membership.inherited && !items[index - 1]?.inherited ? (
        <InheritedHeading membership={membership} colSpan={colSpan} />
      ) : null}
      {children(membership)}
    </Fragment>
  ));
}

function InheritedHeading({ membership, colSpan }: { membership: Membership; colSpan: number }) {
  return (
    <TableRow className="hover:bg-transparent">
      <TableCell colSpan={colSpan} className="bg-foreground/[0.03]">
        <p className="font-medium">
          <Rich
            text={m.access_inherited_heading({
              organization: membership.organization?.name ?? '',
            })}
            tags={{ org: (inner) => inner }}
          />
        </p>
        <p className="text-sm whitespace-normal text-accent">{m.access_inherited_note()}</p>
      </TableCell>
    </TableRow>
  );
}

/** The mark a row the organization grants carries beside its name. */
export function InheritedMark({ membership }: { membership: Membership }) {
  return membership.inherited ? <Badge variant="shaded">{m.access_inherited_badge()}</Badge> : null;
}

/**
 * A row's last cell: its menu, or only Remove when every grant it carries has
 * run out, since the row is then a leftover record. A row the organization
 * grants is read-only here, so its menu only explains it.
 */
export function ActionsCell({
  membership,
  isLastAdmin,
  mayGrant: mayGrantHere,
  mayRemove: mayRemoveHere,
  onOpen,
}: {
  membership: Membership;
  isLastAdmin: boolean;
  mayGrant: boolean;
  mayRemove: boolean;
  onOpen: (panel: MemberPanel) => void;
}) {
  const extension = useAccessExtension();
  const mayGrant = mayGrantHere && !membership.inherited;
  const mayRemove = mayRemoveHere && !membership.inherited;
  // A temporary grant adds a role, which is refused while organizations are off.
  const mayGrow = !extension?.growthRefusal;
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
                {mayGrow ? (
                  <DropdownMenuItem onClick={() => onOpen({ mode: 'grant', membership })}>
                    {m.access_menu_grant_temporarily()}
                  </DropdownMenuItem>
                ) : null}
                <DropdownMenuItem onClick={() => onOpen({ mode: 'privileges', membership })}>
                  {m.access_menu_privileges()}
                </DropdownMenuItem>
                {extension?.menu.map((item) => (
                  <DropdownMenuItem
                    key={item.key}
                    onClick={() => onOpen({ mode: 'extension', key: item.key, membership })}
                  >
                    {item.label}
                  </DropdownMenuItem>
                ))}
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
                  <DropdownMenuLabel>
                    {extension ? m.org_access_last_admin_note() : m.access_last_admin_note()}
                  </DropdownMenuLabel>
                ) : null}
              </>
            ) : null}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </TableCell>
  );
}
