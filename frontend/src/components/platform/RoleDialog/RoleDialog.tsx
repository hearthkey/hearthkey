import { useState, type FormEvent } from 'react'
import {
  Button,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
} from '@/components/primitive'
import { describeError } from '@/lib/api'
import { Rich } from '@/lib/i18n'
import { m } from '@/paraglide/messages'

/** What a new custom role is named, before its rules are edited. */
export interface RoleDraft {
  name: string
  slug: string
  description: string
}

export interface RoleDialogProps {
  isOpen: boolean
  onOpenChange: (open: boolean) => void
  /**
   * The role this one is copied from, when it is a duplicate: its name and
   * description fill the form and its rules come along, which is how a team
   * starts a custom role from a built-in one.
   */
  from?: { name: string; description: string } | null
  isPending?: boolean
  error?: unknown
  onSubmit: (draft: RoleDraft) => void
}

/**
 * A slug from a name: lower case, with anything that is not a letter or a
 * digit becoming a hyphen. Only a suggestion — the field stays editable, and
 * the server has the last word on what a slug may be.
 */
export function slugify(name: string): string {
  return name
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64)
}

const formId = 'role-dialog-form'

/** Name, slug and description for a new custom role. The rules come next, in the editor. */
function RoleDialog({
  isOpen,
  onOpenChange,
  from = null,
  isPending,
  error,
  onSubmit,
}: RoleDialogProps) {
  return (
    <Dialog
      open={isOpen}
      onOpenChange={(open) => {
        if (!open && isPending) return
        onOpenChange(open)
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {from ? (
              <Rich text={m.roles_duplicate_title({ name: from.name })} tags={{ name: (s) => s }} />
            ) : (
              m.roles_new_title()
            )}
          </DialogTitle>
          <DialogDescription>
            {from ? m.roles_duplicate_intro() : m.roles_new_intro()}
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          {/* Keyed on what it is copied from, so reopening it starts clean. */}
          <RoleForm key={from?.name ?? ''} from={from} error={error} onSubmit={onSubmit} />
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" isDisabled={isPending} onClick={() => onOpenChange(false)}>
            {m.common_cancel()}
          </Button>
          <Button type="submit" form={formId} variant="primary" isPending={isPending}>
            {m.roles_create()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function RoleForm({ from, error, onSubmit }: Pick<RoleDialogProps, 'from' | 'error' | 'onSubmit'>) {
  const [name, setName] = useState(from?.name ?? '')
  const [slug, setSlug] = useState(from ? slugify(from.name) : '')
  const [description, setDescription] = useState(from?.description ?? '')
  // The slug follows the name until someone types one of their own.
  const [isSlugOwn, setIsSlugOwn] = useState(false)

  function submit(e: FormEvent) {
    e.preventDefault()
    if (name.trim() === '' || slug.trim() === '') return
    onSubmit({ name: name.trim(), slug: slug.trim(), description })
  }

  return (
    <form id={formId} onSubmit={submit}>
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor="role-name">{m.roles_field_name()}</FieldLabel>
          <Input
            id="role-name"
            dir="auto"
            value={name}
            autoFocus
            required
            autoComplete="off"
            onChange={(e) => {
              setName(e.target.value)
              if (!isSlugOwn) setSlug(slugify(e.target.value))
            }}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="role-slug" hint={m.roles_field_slug_hint()}>
            {m.roles_field_slug()}
          </FieldLabel>
          <Input
            id="role-slug"
            isMono
            dir="ltr"
            value={slug}
            required
            spellCheck={false}
            autoComplete="off"
            onChange={(e) => {
              setIsSlugOwn(true)
              setSlug(e.target.value)
            }}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="role-description" hint={m.roles_field_description_hint()}>
            {m.roles_field_description()}
          </FieldLabel>
          <Input
            id="role-description"
            dir="auto"
            value={description}
            autoComplete="off"
            onChange={(e) => setDescription(e.target.value)}
          />
        </Field>
        <FieldError>{error ? describeError(error) : null}</FieldError>
      </FieldGroup>
    </form>
  )
}

export { RoleDialog }
