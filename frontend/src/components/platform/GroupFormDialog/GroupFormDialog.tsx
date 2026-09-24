import { useState } from 'react';
import type { FormEvent } from 'react';
import {
  Button,
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  TextArea,
} from '@/components/primitive';
import { describeError, isSlugInvalid, slugify } from '@/lib/api';
import { m } from '@/paraglide/messages';

export interface GroupFormValues {
  name: string;
  slug: string;
  description: string;
}

export interface GroupFormDialogProps {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  /** Absent: creating a group, and the slug fills in from the name. Present: editing this one. */
  group?: GroupFormValues;
  isPending?: boolean;
  error?: unknown;
  onSubmit: (values: GroupFormValues) => void;
}

/**
 * Name, slug and description, shared by "New group" (the list pane) and
 * "Edit" (the detail pane): the caller owns the mutation and passes back
 * `isPending` and `error`, so the dialog stays open and shows the failure in
 * place exactly as `ConfirmDialog` does.
 *
 * The caller keys this component (by an edit target's id, or by a counter
 * bumped each time "New" is opened) so a fresh dialog always starts from the
 * right fields: nothing here resyncs state from `isOpen` or `group` after the
 * first render, since a new key already remounts it with fresh `useState`.
 */
function GroupFormDialog({
  isOpen,
  onOpenChange,
  group,
  isPending = false,
  error,
  onSubmit,
}: GroupFormDialogProps) {
  const [name, setName] = useState(group?.name ?? '');
  const [slug, setSlug] = useState(group?.slug ?? '');
  // Editing an existing group never rewrites its slug just because the name
  // changed; only a fresh dialog auto-fills it as the name is typed.
  const [slugTouched, setSlugTouched] = useState(!!group);
  const [description, setDescription] = useState(group?.description ?? '');

  const invalidSlug = isSlugInvalid(slug);

  // The dialog outlives a close, so an edit nobody saved is dropped here
  // rather than left in the fields for whoever opens it next.
  function close() {
    setName(group?.name ?? '');
    setSlug(group?.slug ?? '');
    setSlugTouched(!!group);
    setDescription(group?.description ?? '');
    onOpenChange(false);
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (invalidSlug || !name.trim() || isPending) return;
    onSubmit({ name: name.trim(), slug, description });
  }

  return (
    <Dialog
      open={isOpen}
      onOpenChange={(open) => {
        if (!open && !isPending) close();
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{group ? m.groups_edit_title() : m.groups_new()}</DialogTitle>
        </DialogHeader>
        <form onSubmit={submit}>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="group-form-name">{m.groups_field_name()}</FieldLabel>
              <Input
                id="group-form-name"
                value={name}
                onChange={(e) => {
                  const value = e.target.value;
                  setName(value);
                  if (!slugTouched) setSlug(slugify(value));
                }}
                required
                autoFocus
                autoComplete="off"
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="group-form-slug" hint={m.groups_field_slug_hint()}>
                {m.groups_field_slug()}
              </FieldLabel>
              <Input
                id="group-form-slug"
                dir="ltr"
                value={slug}
                onChange={(e) => {
                  setSlugTouched(true);
                  setSlug(e.target.value);
                }}
                isError={invalidSlug}
                spellCheck={false}
                autoComplete="off"
                required
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="group-form-description" hint={m.groups_field_description_hint()}>
                {m.groups_field_description()}
              </FieldLabel>
              <TextArea
                id="group-form-description"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                rows={2}
              />
            </Field>
            <FieldError>
              {invalidSlug && slug.length > 0
                ? m.groups_field_slug_invalid()
                : error
                  ? describeError(error)
                  : null}
            </FieldError>
          </FieldGroup>
          <DialogFooter className="mt-5">
            <Button type="button" variant="ghost" onClick={close} isDisabled={isPending}>
              {m.common_cancel()}
            </Button>
            <Button
              type="submit"
              variant="primary"
              isPending={isPending}
              isDisabled={invalidSlug || !name.trim()}
            >
              {group ? m.common_save() : m.groups_create()}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export { GroupFormDialog };
