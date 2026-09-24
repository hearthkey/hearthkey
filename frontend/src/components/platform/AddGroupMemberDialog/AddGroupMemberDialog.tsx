import { useEffect, useRef, useState } from 'react';
import { IdCardIcon } from 'lucide-react';
import {
  Avatar,
  Button,
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldError,
  FieldLabel,
  Input,
} from '@/components/primitive';
import { describeError } from '@/lib/api';
import { m } from '@/paraglide/messages';

export interface DirectoryResult {
  id: string;
  name: string;
  email: string;
  /** Their photo, when they have one; the directory answers a `PersonRef`. */
  photoUrl?: string | null;
}

export interface AddGroupMemberDialogProps {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  /** Identities not already a member, offered alongside the directory search. */
  identities: { id: string; name: string }[];
  onSearchUsers: (query: string) => Promise<DirectoryResult[]>;
  onAddUser: (id: string) => Promise<unknown>;
  onAddIdentity: (id: string) => Promise<unknown>;
}

/**
 * A group's members are added from two places at once (D10, M4.3): the
 * instance's user directory, searched by name or email, and the identities
 * that are not already in the group. Each row adds itself; there is no
 * separate "select, then submit" step. The caller keys this component (a
 * counter bumped each time "Add" is opened) so a fresh dialog always starts
 * with an empty search.
 */
function AddGroupMemberDialog({
  isOpen,
  onOpenChange,
  identities,
  onSearchUsers,
  onAddUser,
  onAddIdentity,
}: AddGroupMemberDialogProps) {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<DirectoryResult[]>([]);
  const [searching, setSearching] = useState(false);
  const [pending, setPending] = useState<string | null>(null);
  const [error, setError] = useState<unknown>(null);
  const debounce = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Only ever clears a timer left running when the dialog goes away, never
  // sets state itself: nothing here is a state sync, so the rule against
  // deriving state from an effect does not apply.
  useEffect(() => () => (debounce.current ? clearTimeout(debounce.current) : undefined), []);

  function search(value: string) {
    setQuery(value);
    if (debounce.current) clearTimeout(debounce.current);
    const needle = value.trim();
    if (!needle) {
      setResults([]);
      setSearching(false);
      return;
    }
    setSearching(true);
    debounce.current = setTimeout(() => {
      onSearchUsers(needle)
        .then((found) => setResults(found))
        .catch((err: unknown) => setError(err))
        .finally(() => setSearching(false));
    }, 150);
  }

  async function addUser(user: DirectoryResult) {
    setPending(`user:${user.id}`);
    setError(null);
    try {
      await onAddUser(user.id);
      setResults((r) => r.filter((u) => u.id !== user.id));
    } catch (err) {
      setError(err);
    } finally {
      setPending(null);
    }
  }

  async function addIdentity(id: string) {
    setPending(`identity:${id}`);
    setError(null);
    try {
      await onAddIdentity(id);
    } catch (err) {
      setError(err);
    } finally {
      setPending(null);
    }
  }

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.groups_add_dialog_title()}</DialogTitle>
        </DialogHeader>
        <div className="space-y-5">
          <Field>
            <FieldLabel htmlFor="group-member-search">{m.groups_add_search_label()}</FieldLabel>
            <Input
              id="group-member-search"
              type="search"
              value={query}
              onChange={(e) => search(e.target.value)}
              placeholder={m.groups_add_search_placeholder()}
              autoFocus
              autoComplete="off"
            />
            {query.trim() ? (
              <ul className="max-h-40 divide-y divide-border overflow-y-auto rounded-md border border-border">
                {searching ? (
                  <li className="px-2.5 py-2 text-sm text-accent">{m.common_loading()}</li>
                ) : results.length === 0 ? (
                  <li className="px-2.5 py-2 text-sm text-accent">{m.groups_add_search_empty()}</li>
                ) : (
                  results.map((u) => (
                    <li key={u.id} className="flex items-center gap-2 px-2.5 py-1.5">
                      <Avatar name={u.name} photoUrl={u.photoUrl} size="sm" />
                      <span className="min-w-0 flex-1">
                        <bdi className="block truncate text-sm">{u.name}</bdi>
                        <span dir="ltr" className="block truncate text-xs text-accent">
                          {u.email}
                        </span>
                      </span>
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => addUser(u)}
                        isPending={pending === `user:${u.id}`}
                        isDisabled={pending !== null}
                      >
                        {m.groups_add_row_button()}
                      </Button>
                    </li>
                  ))
                )}
              </ul>
            ) : null}
          </Field>

          <div>
            <div className="mb-1.5 text-sm font-medium">{m.groups_add_identities_title()}</div>
            {identities.length === 0 ? (
              <p className="text-sm text-accent">{m.groups_add_identities_empty()}</p>
            ) : (
              <ul className="max-h-40 divide-y divide-border overflow-y-auto rounded-md border border-border">
                {identities.map((i) => (
                  <li key={i.id} className="flex items-center gap-2 px-2.5 py-1.5">
                    <Avatar name={i.name} size="sm" shape="square">
                      <IdCardIcon className="size-3.5" />
                    </Avatar>
                    <span dir="ltr" className="min-w-0 flex-1 truncate font-mono text-[13px]">
                      {i.name}
                    </span>
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => addIdentity(i.id)}
                      isPending={pending === `identity:${i.id}`}
                      isDisabled={pending !== null}
                    >
                      {m.groups_add_row_button()}
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </div>

          <FieldError>{error ? describeError(error) : null}</FieldError>
        </div>
        <DialogFooter className="mt-5">
          <Button onClick={() => onOpenChange(false)}>{m.common_close()}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export { AddGroupMemberDialog };
