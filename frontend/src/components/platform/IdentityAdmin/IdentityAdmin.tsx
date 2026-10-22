import { useCallback, useEffect, useState } from 'react';
import type { FormEvent, ReactNode } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { PlusIcon } from 'lucide-react';
import {
  Badge,
  Button,
  CopyButton,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  Pagination,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Sheet,
  SheetBody,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import {
  createIdentity,
  deleteIdentity,
  describeError,
  identitiesKey,
  identityPageQueryOptions,
  rotateIdentity,
  updateIdentity,
} from '@/lib/api';
import type { Identity, IdentityCredentials, OrganizationRef, OrganizationScope } from '@/lib/api';
import { fullTime, timeAgo } from '@/lib/format';
import { Rich } from '@/lib/i18n';
import { usePagination, useSearchBox } from '@/lib/pagination';
import { m } from '@/paraglide/messages';
import { ConfirmDialog } from '../ConfirmDialog';
import { IdentityCredentialsPanel } from '../IdentityCredentialsPanel';

/** The table's part of its page's address, and how to change it. */
export interface IdentityAdminAddress {
  search?: string;
  cursor?: string;
  /** Replaces the entry with this search text, back at the first page. */
  onSearch: (text: string | undefined) => void;
  /** Moves to the page `cursor` starts, pushing an entry unless `replace`. */
  onCursor: (cursor: string | undefined, replace: boolean) => void;
}

export interface IdentityAdminProps {
  /** Absent: the identities the caller manages on the instance. Present: one organization's. */
  scope?: OrganizationScope;
  address: IdentityAdminAddress;
  /** `identity: create` where the identities are made; the server resolves it. */
  mayCreate: boolean;
  /** Beside the New identity button when something turns it off (organizations turned off): why. */
  createRefusal?: ReactNode;
  /** Rename and rotate, and delete; the list holds only identities the caller manages. */
  may?: { edit: boolean; delete: boolean };
  /**
   * Instance scope only: where the caller may make one, the instance (null)
   * and each organization that allows it, in the order offered. Absent, a new
   * identity goes where the server puts it by default. With more than one,
   * New identity asks; with one organization, it says so.
   */
  owners?: (OrganizationRef | null)[];
}

type PanelState =
  | null
  | { mode: 'new' }
  | { mode: 'credentials'; creds: IdentityCredentials; why: 'created' | 'rotated' };

/**
 * The machine identities of a scope: those the caller manages on the
 * instance (the identities page), or one organization's own (its Identities
 * tab). One page of them, searched on the server; New identity, an inline
 * rename, rotating the client secret and deleting. A client secret is a
 * mutation answer shown once in a sheet only its own button closes.
 */
export function IdentityAdmin({
  scope,
  address,
  mayCreate,
  createRefusal,
  may = { edit: true, delete: true },
  owners,
}: IdentityAdminProps) {
  const typed = address.search ?? '';
  const [search, setSearch] = useSearchBox(address.search, address.onSearch);
  const { data: page, pagination } = usePagination(
    { filters: { search: typed }, cursor: address.cursor, setCursor: address.onCursor },
    (params) => identityPageQueryOptions(params, scope),
    (d) => d.items.length,
  );
  const [panel, setPanel] = useState<PanelState>(null);
  const closePanel = useCallback(() => setPanel(null), []);
  const showCredentials = (creds: IdentityCredentials, why: 'created' | 'rotated') =>
    setPanel({ mode: 'credentials', creds, why });

  return (
    <>
      <div className="flex flex-wrap items-center gap-3">
        <Input
          type="search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder={m.identities_search()}
          aria-label={m.identities_search()}
          className="max-w-56"
        />
        {mayCreate ? (
          <div className="ms-auto flex items-center gap-3">
            {createRefusal}
            <Button
              variant="primary"
              isDisabled={!!createRefusal}
              onClick={() => setPanel({ mode: 'new' })}
            >
              <PlusIcon />
              {m.identities_new()}
            </Button>
          </div>
        ) : null}
      </div>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.identities_column_name()}</TableHead>
            <TableHead>{m.identities_column_client_id()}</TableHead>
            <TableHead>{m.identities_column_last_login()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={4}>
              {typed === '' ? m.identities_empty() : m.identities_empty_filtered()}
            </TableEmpty>
          ) : (
            page.items.map((i) => (
              <IdentityRow
                key={i.id}
                scope={scope}
                identity={i}
                may={may}
                onRotated={(c) => showCredentials(c, 'rotated')}
              />
            ))
          )}
        </TableBody>
      </Table>
      <Pagination {...pagination} />

      <Sheet
        open={panel !== null}
        onOpenChange={(o) => !o && closePanel()}
        isDismissable={panel?.mode !== 'credentials'}
      >
        <SheetContent>
          <SheetHeader>
            <SheetTitle>
              {panel?.mode === 'credentials' ? (
                panel.why === 'created' ? (
                  <Rich
                    text={m.identities_credentials_created_title({ name: panel.creds.name })}
                    tags={{ name: (s) => s }}
                  />
                ) : (
                  <Rich
                    text={m.identities_credentials_rotated_title({ name: panel.creds.name })}
                    tags={{ name: (s) => s }}
                  />
                )
              ) : (
                m.identities_new()
              )}
            </SheetTitle>
            {panel?.mode === 'credentials' ? (
              <SheetDescription>{m.identities_credentials_description()}</SheetDescription>
            ) : null}
          </SheetHeader>
          <SheetBody>
            {panel?.mode === 'new' ? (
              <CreateForm
                scope={scope}
                owners={owners}
                onCreated={(c) => showCredentials(c, 'created')}
                onCancel={closePanel}
              />
            ) : panel?.mode === 'credentials' ? (
              <IdentityCredentialsPanel creds={panel.creds} onDone={closePanel} />
            ) : null}
          </SheetBody>
        </SheetContent>
      </Sheet>
    </>
  );
}

function IdentityRow({
  scope,
  identity,
  may,
  onRotated,
}: {
  scope?: OrganizationScope;
  identity: Identity;
  may: { edit: boolean; delete: boolean };
  onRotated: (c: IdentityCredentials) => void;
}) {
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [saved, setSaved] = useState(false);
  const [confirm, setConfirm] = useState<null | 'rotate' | 'delete'>(null);
  const invalidate = () => queryClient.invalidateQueries({ queryKey: identitiesKey(scope) });

  // The inline edit closes on save, so the row itself says it happened, briefly.
  useEffect(() => {
    if (!saved) return;
    const timer = setTimeout(() => setSaved(false), 4_000);
    return () => clearTimeout(timer);
  }, [saved]);

  const rotate = useMutation({
    mutationFn: () => rotateIdentity(identity.id, scope),
    onSuccess: async (creds) => {
      setConfirm(null);
      await invalidate();
      onRotated(creds);
    },
  });
  const remove = useMutation({
    mutationFn: () => deleteIdentity(identity.id, scope),
    onSuccess: async () => {
      setConfirm(null);
      await invalidate();
    },
  });

  if (editing) {
    return (
      <TableRow className="bg-container-hover hover:bg-container-hover">
        <TableCell colSpan={4}>
          <EditForm
            scope={scope}
            identity={identity}
            onDone={(changed) => {
              setEditing(false);
              if (changed) setSaved(true);
            }}
          />
        </TableCell>
      </TableRow>
    );
  }

  return (
    <TableRow>
      <TableCell className="font-medium">
        <span className="inline-flex items-center gap-2">
          {identity.name}
          {/* On the instance's list, one an organization owns says whose it is. */}
          {!scope && identity.organization ? (
            <Badge variant="outline" className="font-normal">
              <bdi>{identity.organization.name}</bdi>
            </Badge>
          ) : null}
          {saved ? (
            <Badge variant="success" role="status">
              {m.identities_saved()}
            </Badge>
          ) : null}
        </span>
      </TableCell>
      <TableCell>
        <span className="inline-flex items-center gap-1">
          <code dir="ltr" className="font-mono text-[13px] text-label">
            {identity.clientId}
          </code>
          <CopyButton value={identity.clientId} />
        </span>
      </TableCell>
      <TableCell className="whitespace-nowrap text-label">
        {identity.lastLoginAt ? (
          <time dateTime={identity.lastLoginAt} title={fullTime(identity.lastLoginAt)}>
            {timeAgo(identity.lastLoginAt)}
          </time>
        ) : (
          <span className="text-muted">{m.identities_never()}</span>
        )}
      </TableCell>
      <TableCell variant="action">
        <span className="inline-flex gap-1">
          {may.edit ? (
            <>
              <Button variant="ghost" size="sm" onClick={() => setEditing(true)}>
                {m.identities_edit()}
              </Button>
              <Button variant="ghost" size="sm" onClick={() => setConfirm('rotate')}>
                {m.identities_rotate()}
              </Button>
            </>
          ) : null}
          {may.delete ? (
            <Button variant="ghost" size="sm" onClick={() => setConfirm('delete')}>
              {m.common_delete()}
            </Button>
          ) : null}
        </span>
        <ConfirmDialog
          isOpen={confirm === 'rotate'}
          onOpenChange={(o) => !o && setConfirm(null)}
          onConfirm={() => rotate.mutate()}
          title={
            <Rich
              text={m.identities_rotate_confirm_title({ name: identity.name })}
              tags={{ name: (s) => s }}
            />
          }
          description={m.identities_rotate_confirm_description()}
          confirmLabel={m.identities_rotate()}
          variant="primary"
          isPending={rotate.isPending}
          error={rotate.error}
        />
        <ConfirmDialog
          isOpen={confirm === 'delete'}
          onOpenChange={(o) => !o && setConfirm(null)}
          onConfirm={() => remove.mutate()}
          title={
            <Rich
              text={m.identities_delete_confirm_title({ name: identity.name })}
              tags={{ name: (s) => s }}
            />
          }
          description={m.identities_delete_confirm_description()}
          confirmLabel={m.common_delete()}
          isPending={remove.isPending}
          error={remove.error}
        />
      </TableCell>
    </TableRow>
  );
}

/**
 * Inline edit of the name, inside the row. `onDone` says whether anything was
 * written. What an identity may read is its project memberships, changed on a
 * project's access page, not here.
 */
function EditForm({
  scope,
  identity,
  onDone,
}: {
  scope?: OrganizationScope;
  identity: Identity;
  onDone: (changed: boolean) => void;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(identity.name);
  const update = useMutation({
    mutationFn: () =>
      name.trim() === identity.name
        ? Promise.resolve(null)
        : updateIdentity(identity.id, { name: name.trim() }, scope),
    onSuccess: async (updated) => {
      if (updated) await queryClient.invalidateQueries({ queryKey: identitiesKey(scope) });
      onDone(updated !== null);
    },
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    if (name.trim()) update.mutate();
  }

  return (
    <form onSubmit={submit} className="grid max-w-2xl gap-4 py-1 sm:grid-cols-2">
      <Field>
        <FieldLabel htmlFor={`name-${identity.id}`}>{m.identities_field_name()}</FieldLabel>
        <Input
          id={`name-${identity.id}`}
          value={name}
          onChange={(e) => setName(e.target.value)}
          required
          autoFocus
          autoComplete="off"
        />
      </Field>
      <div className="sm:col-span-2">
        <FieldError>{update.isError ? describeError(update.error) : null}</FieldError>
      </div>
      <div className="flex gap-2 sm:col-span-2">
        <Button
          type="submit"
          variant="primary"
          size="sm"
          isDisabled={!name.trim()}
          isPending={update.isPending}
        >
          {m.common_save()}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => onDone(false)}
          isDisabled={update.isPending}
        >
          {m.common_cancel()}
        </Button>
      </div>
    </form>
  );
}

/** The select's value for the instance: an id is never empty. */
const instanceOwner = '';

function CreateForm({
  scope,
  owners,
  onCreated,
  onCancel,
}: {
  scope?: OrganizationScope;
  owners?: (OrganizationRef | null)[];
  onCreated: (c: IdentityCredentials) => void;
  onCancel: () => void;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState('');
  const [owner, setOwner] = useState(owners?.[0]?.id ?? instanceOwner);
  const ownerName = (o: OrganizationRef | null) => o?.name ?? m.identities_owner_instance();
  const create = useMutation({
    mutationFn: () =>
      createIdentity(
        // The instance is the default for whoever has a choice, so it is sent as nothing.
        owner === instanceOwner
          ? { name: name.trim() }
          : { name: name.trim(), organizationId: owner },
        scope,
      ),
    onSuccess: async (creds) => {
      await queryClient.invalidateQueries({ queryKey: identitiesKey(scope) });
      onCreated(creds);
    },
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    if (name.trim()) create.mutate();
  }

  return (
    <form onSubmit={submit} className="space-y-6">
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor="new-name" hint="jellyfin">
            {m.identities_field_name()}
          </FieldLabel>
          <Input
            id="new-name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
            autoFocus
            autoComplete="off"
          />
        </Field>
        {owners && owners.length > 1 ? (
          <Field>
            <FieldLabel htmlFor="new-owner">{m.identities_field_owner()}</FieldLabel>
            <Select
              items={owners.map((o) => ({ value: o?.id ?? instanceOwner, label: ownerName(o) }))}
              value={owner}
              onValueChange={(value) => setOwner(String(value ?? instanceOwner))}
            >
              <SelectTrigger id="new-owner">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {owners.map((o) => (
                  <SelectItem key={o?.id ?? instanceOwner} value={o?.id ?? instanceOwner}>
                    <bdi>{ownerName(o)}</bdi>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <FieldDescription>{m.identities_owner_hint()}</FieldDescription>
          </Field>
        ) : owners?.length === 1 && owners[0] ? (
          <p className="text-sm text-accent">
            <Rich
              text={m.identities_owner_only({ organization: owners[0].name })}
              tags={{ org: (s) => s }}
            />
          </p>
        ) : null}
        <FieldError>{create.isError ? describeError(create.error) : null}</FieldError>
      </FieldGroup>
      <div className="flex gap-2">
        <Button
          type="submit"
          variant="primary"
          isDisabled={!name.trim()}
          isPending={create.isPending}
        >
          {m.identities_create()}
        </Button>
        <Button variant="ghost" onClick={onCancel} isDisabled={create.isPending}>
          {m.common_cancel()}
        </Button>
      </div>
    </form>
  );
}
