import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import {
  Button,
  Checkbox,
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  RadioGroup,
  RadioGroupItem,
  Spinner,
  TextArea,
} from '@/components/primitive';
import { CopyBox } from '@/components/platform';
import {
  describeError,
  directoryUsersQueryOptions,
  isSlugInvalid,
  slugify,
  statusQueryOptions,
} from '@/lib/api';
import type { UserRef } from '@/lib/api';
import { cn } from '@/lib/cn';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { createOrganization } from '@/ee/api';
import type {
  CreateOrganizationRequest,
  CreatedOrganization,
  FirstAdmin,
  Organization,
} from '@/ee/api';

type AdminChoice = FirstAdmin['type'];

/**
 * A new organization: its name, slug and description, and who administers it
 * first: the creator, someone who already has an account here (who becomes a
 * member from outside it, as its admin), or an address, which invites a new
 * person the organization owns. An invitation's link is a one-time answer,
 * shown here and kept nowhere else; the dialog then only closes by its button.
 */
export function CreateOrganizationDialog({
  isOpen,
  onOpenChange,
  onCreated,
}: {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: (organization: Organization) => void;
}) {
  // Mounted only while open, so every opening starts with empty fields.
  return (
    <Dialog
      open={isOpen}
      onOpenChange={(open) => {
        if (!open) onOpenChange(false);
      }}
    >
      {isOpen ? <CreateForm onCancel={() => onOpenChange(false)} onCreated={onCreated} /> : null}
    </Dialog>
  );
}

function CreateForm({
  onCancel,
  onCreated,
}: {
  onCancel: () => void;
  onCreated: (organization: Organization) => void;
}) {
  const mailConfigured = useQuery(statusQueryOptions).data?.mailConfigured ?? false;
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugTouched, setSlugTouched] = useState(false);
  const [description, setDescription] = useState('');
  const [choice, setChoice] = useState<AdminChoice>('self');
  const [person, setPerson] = useState<UserRef | null>(null);
  const [email, setEmail] = useState('');
  const [sendMail, setSendMail] = useState(true);

  const create = useMutation({
    mutationFn: (input: CreateOrganizationRequest) => createOrganization(input),
    // The link in an answer is shown once: never written to a query.
    gcTime: 0,
    onSuccess: (created) => {
      if (!created.invite) onCreated(created.organization);
    },
  });
  const created: CreatedOrganization | undefined = create.data;
  const invalidSlug = slug !== '' && isSlugInvalid(slug);
  const firstAdmin: FirstAdmin | null =
    choice === 'self'
      ? { type: 'self' }
      : choice === 'user'
        ? person
          ? { type: 'user', id: person.id }
          : null
        : email.trim()
          ? { type: 'email', email: email.trim() }
          : null;
  const isReady = name.trim() !== '' && !invalidSlug && firstAdmin !== null;

  function submit(event: FormEvent) {
    event.preventDefault();
    if (!isReady || create.isPending) return;
    create.mutate({
      name: name.trim(),
      ...(slug ? { slug } : {}),
      ...(description.trim() ? { description: description.trim() } : {}),
      firstAdmin: firstAdmin!,
      ...(firstAdmin!.type === 'email' ? { sendMail: mailConfigured && sendMail } : {}),
    });
  }

  if (created?.invite) {
    const invite = created.invite;
    return (
      <DialogContent showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>
            <Rich
              text={m.orgs_created_title({ name: created.organization.name })}
              tags={{ name: (s) => <bdi>{s}</bdi> }}
            />
          </DialogTitle>
          <DialogDescription>
            {invite.mailSent ? (
              <Rich
                text={m.orgs_created_invite_sent({ email: invite.user.email })}
                tags={{ email: (s) => <bdi dir="ltr">{s}</bdi> }}
              />
            ) : (
              <Rich
                text={m.orgs_created_invite_not_sent({ email: invite.user.email })}
                tags={{ email: (s) => <bdi dir="ltr">{s}</bdi> }}
              />
            )}
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <CopyBox label={m.orgs_created_invite_link()} value={invite.link} />
        </DialogBody>
        <DialogFooter>
          <Button variant="primary" onClick={() => onCreated(created.organization)}>
            {m.orgs_created_done()}
          </Button>
        </DialogFooter>
      </DialogContent>
    );
  }

  return (
    <DialogContent>
      <DialogHeader>
        <DialogTitle>{m.orgs_new()}</DialogTitle>
        <DialogDescription>{m.orgs_new_description()}</DialogDescription>
      </DialogHeader>
      <DialogBody>
        <form id="create-organization" onSubmit={submit}>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="org-name">{m.orgs_field_name()}</FieldLabel>
              <Input
                id="org-name"
                value={name}
                autoFocus
                autoComplete="off"
                onChange={(e) => {
                  setName(e.target.value);
                  if (!slugTouched) setSlug(slugify(e.target.value));
                }}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="org-slug" hint={m.orgs_field_slug_hint()}>
                {m.orgs_field_slug()}
              </FieldLabel>
              <Input
                id="org-slug"
                dir="ltr"
                isMono
                spellCheck={false}
                autoComplete="off"
                value={slug}
                isError={invalidSlug}
                onChange={(e) => {
                  setSlugTouched(true);
                  setSlug(e.target.value);
                }}
              />
              {invalidSlug ? <FieldError>{m.orgs_field_slug_invalid()}</FieldError> : null}
            </Field>
            <Field>
              <FieldLabel htmlFor="org-description" hint={m.common_optional()}>
                {m.orgs_field_description()}
              </FieldLabel>
              <TextArea
                id="org-description"
                rows={2}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </Field>
            <Field>
              <RadioGroup<AdminChoice>
                aria-labelledby="org-first-admin-label"
                value={choice}
                onValueChange={setChoice}
                className="gap-1.5"
              >
                <FieldLabel id="org-first-admin-label">{m.orgs_field_first_admin()}</FieldLabel>
                <div className="flex flex-col gap-3">
                  <label className="flex items-start gap-3 text-sm">
                    <RadioGroupItem value="self" />
                    <span>
                      <span className="font-medium text-foreground">
                        {m.orgs_first_admin_self()}
                      </span>
                      <span className="block text-accent">
                        {m.orgs_first_admin_self_description()}
                      </span>
                    </span>
                  </label>
                  <label className="flex items-start gap-3 text-sm">
                    <RadioGroupItem value="user" />
                    <span>
                      <span className="font-medium text-foreground">
                        {m.orgs_first_admin_user()}
                      </span>
                      <span className="block text-accent">
                        {m.orgs_first_admin_user_description()}
                      </span>
                    </span>
                  </label>
                  <label className="flex items-start gap-3 text-sm">
                    <RadioGroupItem value="email" />
                    <span>
                      <span className="font-medium text-foreground">
                        {m.orgs_first_admin_email()}
                      </span>
                      <span className="block text-accent">
                        {m.orgs_first_admin_email_description()}
                      </span>
                    </span>
                  </label>
                </div>
              </RadioGroup>
            </Field>
            {choice === 'user' ? <PersonPicker chosen={person} onChoose={setPerson} /> : null}
            {choice === 'email' ? (
              <>
                <Field>
                  <FieldLabel htmlFor="org-admin-email">{m.orgs_field_admin_email()}</FieldLabel>
                  <Input
                    id="org-admin-email"
                    type="email"
                    dir="ltr"
                    autoComplete="off"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                  />
                </Field>
                {mailConfigured ? (
                  <Checkbox checked={sendMail} onCheckedChange={setSendMail}>
                    {m.orgs_field_send_mail()}
                  </Checkbox>
                ) : (
                  <FieldDescription>{m.orgs_field_no_mail()}</FieldDescription>
                )}
              </>
            ) : null}
            <FieldError>{create.isError ? describeError(create.error) : null}</FieldError>
          </FieldGroup>
        </form>
      </DialogBody>
      <DialogFooter>
        <Button variant="ghost" onClick={onCancel} isDisabled={create.isPending}>
          {m.common_cancel()}
        </Button>
        <Button
          type="submit"
          form="create-organization"
          variant="primary"
          isPending={create.isPending}
          isDisabled={!isReady}
        >
          {m.orgs_create()}
        </Button>
      </DialogFooter>
    </DialogContent>
  );
}

/** Someone with an account here, found in the directory by name or address. */
function PersonPicker({
  chosen,
  onChoose,
}: {
  chosen: UserRef | null;
  onChoose: (person: UserRef | null) => void;
}) {
  const [search, setSearch] = useState('');
  const query = search.trim();
  const directory = useQuery({ ...directoryUsersQueryOptions(query), enabled: query.length > 1 });
  const found = directory.data ?? [];
  const items = chosen && !found.some(({ id }) => id === chosen.id) ? [chosen, ...found] : found;
  return (
    <Field>
      <FieldLabel htmlFor="org-admin-person" hint={m.access_add_search_hint()}>
        {m.orgs_field_admin_person()}
      </FieldLabel>
      <Combobox<UserRef>
        items={items}
        filter={null}
        value={chosen}
        onValueChange={onChoose}
        inputValue={search}
        onInputValueChange={setSearch}
        itemToStringLabel={(value) => value.name}
        isItemEqualToValue={(item, value) => item.id === value.id}
      >
        <ComboboxInput id="org-admin-person" autoComplete="off" />
        <ComboboxContent>
          <ComboboxEmpty>
            {query.length < 2 ? (
              m.access_add_search_prompt()
            ) : directory.isPending ? (
              <Spinner className="text-accent" />
            ) : (
              m.access_add_search_empty()
            )}
          </ComboboxEmpty>
          <ComboboxList>
            {(item: UserRef) => (
              <ComboboxItem key={item.id} value={item}>
                <bdi className="truncate">{item.name}</bdi>
                <bdi dir="ltr" className={cn('truncate text-xs text-muted')}>
                  {item.email}
                </bdi>
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
      {chosen ? (
        <FieldDescription>
          <bdi dir="ltr">{chosen.email}</bdi>
        </FieldDescription>
      ) : null}
    </Field>
  );
}
