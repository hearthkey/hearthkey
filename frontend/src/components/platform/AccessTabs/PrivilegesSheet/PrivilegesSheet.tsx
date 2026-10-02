import { useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Badge,
  Button,
  Checkbox,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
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
  Spinner,
  TextArea,
} from '@/components/primitive';
import { RuleWords } from '../../EffectiveAccess';
import {
  createPrivilege,
  deletePrivilege,
  describeError,
  isOrganizationScope,
  membershipsKey,
  privilegesQueryOptions,
} from '@/lib/api';
import type { AccessScope, Membership, Privilege, Rule } from '@/lib/api';
import { durationLeft, shortDate } from '@/lib/format';
import { m } from '@/paraglide/messages';
import { DurationField } from '../DurationField';
import { useAccessExtension } from '../extension';

/** The two shorthands the add form offers, beside the document itself. */
const shorthands = {
  read: ['describeSecret', 'readValue'],
  write: ['describeSecret', 'readValue', 'create', 'edit', 'delete'],
};

function shorthandDocument(shape: 'read' | 'write', environment: string, path: string): Rule[] {
  const conditions: Record<string, unknown> = {};
  if (environment) conditions.environment = environment;
  if (path.trim()) conditions.secretPath = { $glob: path.trim() };
  const rule: Rule = { subject: 'secrets', action: shorthands[shape] };
  if (Object.keys(conditions).length > 0) rule.conditions = conditions as Rule['conditions'];
  return [rule];
}

export function PrivilegesSheet({
  project,
  membership,
  environments,
  onClose,
}: {
  project: AccessScope;
  membership: Membership;
  environments: { slug: string; name: string }[];
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const extension = useAccessExtension();
  // An organization's membership grants at the organization itself (two
  // things only: making projects and making identities), or a document that
  // applies in every project it owns, which is the project's own grammar.
  const inOrganization = isOrganizationScope(project);
  const [target, setTarget] = useState<'scope' | 'projects'>(inOrganization ? 'scope' : 'projects');
  const [grants, setGrants] = useState<string[]>(['project']);
  const privileges = useQuery(privilegesQueryOptions(project, membership.id));
  const [slug, setSlug] = useState('');
  const [shape, setShape] = useState<'read' | 'write' | 'json'>('read');
  const [environment, setEnvironment] = useState('');
  const [path, setPath] = useState('');
  const [range, setRange] = useState('');
  const [text, setText] = useState('');

  const invalidate = () =>
    Promise.all([
      queryClient.invalidateQueries({
        queryKey: privilegesQueryOptions(project, membership.id).queryKey,
      }),
      queryClient.invalidateQueries({
        queryKey: membershipsKey(project),
      }),
    ]);

  const parsed = useMemo(() => {
    if (target === 'scope') {
      return grants.length > 0
        ? grants.map((subject): Rule => ({ subject, action: ['create'] }))
        : null;
    }
    if (shape !== 'json') return shorthandDocument(shape, environment, path);
    try {
      const document: unknown = JSON.parse(text);
      return Array.isArray(document) ? (document as Rule[]) : null;
    } catch {
      return null;
    }
  }, [target, grants, shape, environment, path, text]);

  const add = useMutation({
    mutationFn: () =>
      createPrivilege(project, membership.id, {
        slug: slug.trim(),
        permissions: parsed ?? [],
        ...(range ? { temporaryRange: range } : {}),
        ...(inOrganization ? { target } : {}),
      }),
    onSuccess: async () => {
      setSlug('');
      setText('');
      await invalidate();
    },
  });

  const remove = useMutation({
    mutationFn: (privilege: Privilege) => deletePrivilege(project, membership.id, privilege.slug),
    onSuccess: invalidate,
  });

  function pickShape(next: 'read' | 'write' | 'json') {
    // The JSON tab opens on the document the shorthand describes, so the two
    // views are always the same document.
    if (next === 'json' && shape !== 'json') {
      setText(JSON.stringify(shorthandDocument(shape, environment, path), null, 2));
    }
    setShape(next);
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (slug.trim() && parsed) add.mutate();
  }

  return (
    <Sheet open onOpenChange={(open) => !open && onClose()}>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>{m.access_privileges_title()}</SheetTitle>
          <SheetDescription>{m.access_privileges_description()}</SheetDescription>
        </SheetHeader>
        <SheetBody className="space-y-6">
          {privileges.isPending ? <Spinner className="text-accent" /> : null}
          {privileges.data?.length === 0 ? (
            <p className="text-sm text-accent">{m.access_privileges_empty()}</p>
          ) : null}
          <ul className="space-y-3">
            {(privileges.data ?? []).map((privilege) => (
              <li
                key={privilege.id}
                className="flex items-start gap-2 rounded-md border border-border p-3"
              >
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <bdi dir="ltr" className="font-mono text-[13px] font-medium">
                      {privilege.slug}
                    </bdi>
                    {inOrganization ? (
                      <Badge variant="outline">
                        {privilege.target === 'scope'
                          ? m.access_privileges_target_scope()
                          : m.access_privileges_target_projects()}
                      </Badge>
                    ) : null}
                    {privilege.expired && privilege.temporaryAccessEndTime ? (
                      <Badge variant="shaded">
                        {m.access_role_expired({
                          date: shortDate(privilege.temporaryAccessEndTime),
                        })}
                      </Badge>
                    ) : null}
                    {privilege.isTemporary &&
                    !privilege.expired &&
                    privilege.temporaryAccessEndTime ? (
                      <Badge variant="warning">
                        {m.access_role_left({
                          time: durationLeft(privilege.temporaryAccessEndTime),
                        })}
                      </Badge>
                    ) : null}
                  </div>
                  <ul className="space-y-0.5 text-sm text-accent">
                    {privilege.permissions.map((rule, index) => (
                      <li key={index}>
                        <RuleWords rule={rule} />
                      </li>
                    ))}
                  </ul>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={m.access_privileges_remove({ slug: privilege.slug })}
                  isPending={remove.isPending && remove.variables?.id === privilege.id}
                  onClick={() => remove.mutate(privilege)}
                >
                  {m.access_menu_remove()}
                </Button>
              </li>
            ))}
          </ul>
          <FieldError>{remove.isError ? describeError(remove.error) : null}</FieldError>

          {extension?.growthRefusal ? (
            <div className="border-t border-border pt-4">{extension.growthRefusal}</div>
          ) : (
            <form onSubmit={submit} className="space-y-4 border-t border-border pt-4">
              <h3 className="text-sm font-medium">{m.access_privileges_add()}</h3>
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="privilege-slug" hint={m.access_privileges_slug_hint()}>
                    {m.access_privileges_slug_label()}
                  </FieldLabel>
                  <Input
                    id="privilege-slug"
                    isMono
                    dir="ltr"
                    autoComplete="off"
                    value={slug}
                    onChange={(event) => setSlug(event.target.value)}
                  />
                </Field>
                {inOrganization ? (
                  <Field>
                    <FieldLabel>{m.access_privileges_target_label()}</FieldLabel>
                    <div className="flex flex-wrap gap-2">
                      {(['scope', 'projects'] as const).map((option) => (
                        <Button
                          key={option}
                          size="sm"
                          variant={target === option ? 'primary' : 'outline'}
                          aria-pressed={target === option}
                          onClick={() => setTarget(option)}
                        >
                          {option === 'scope'
                            ? m.access_privileges_target_scope()
                            : m.access_privileges_target_projects()}
                        </Button>
                      ))}
                    </div>
                  </Field>
                ) : null}
                {target === 'scope' ? (
                  <Field>
                    <FieldLabel>{m.access_privileges_grants_label()}</FieldLabel>
                    <div className="flex flex-col gap-2">
                      {(['project', 'identity'] as const).map((subject) => (
                        <Checkbox
                          key={subject}
                          checked={grants.includes(subject)}
                          onCheckedChange={(checked) =>
                            setGrants((now) =>
                              checked ? [...now, subject] : now.filter((s) => s !== subject),
                            )
                          }
                        >
                          {subject === 'project'
                            ? m.access_privileges_grant_projects()
                            : m.access_privileges_grant_identities()}
                        </Checkbox>
                      ))}
                    </div>
                  </Field>
                ) : (
                  <>
                    <Field>
                      <FieldLabel>{m.access_privileges_shape_label()}</FieldLabel>
                      <div className="flex flex-wrap gap-2">
                        {(['read', 'write', 'json'] as const).map((option) => (
                          <Button
                            key={option}
                            size="sm"
                            variant={shape === option ? 'primary' : 'outline'}
                            aria-pressed={shape === option}
                            onClick={() => pickShape(option)}
                          >
                            {option === 'read'
                              ? m.access_privileges_shape_read()
                              : option === 'write'
                                ? m.access_privileges_shape_write()
                                : m.access_privileges_shape_json()}
                          </Button>
                        ))}
                      </div>
                    </Field>
                    {shape === 'json' ? (
                      <Field>
                        <FieldLabel htmlFor="privilege-json">
                          {m.access_privileges_json_label()}
                        </FieldLabel>
                        <TextArea
                          id="privilege-json"
                          isMono
                          dir="ltr"
                          rows={8}
                          spellCheck={false}
                          value={text}
                          isError={parsed === null}
                          onChange={(event) => setText(event.target.value)}
                        />
                        {parsed === null ? (
                          <FieldError>{m.access_privileges_json_invalid()}</FieldError>
                        ) : null}
                      </Field>
                    ) : (
                      <>
                        <Field>
                          <FieldLabel htmlFor="privilege-environment">
                            {m.access_privileges_environment_label()}
                          </FieldLabel>
                          <Select
                            items={[
                              { value: '', label: m.access_privileges_environment_any() },
                              ...environments.map((e) => ({ value: e.slug, label: e.slug })),
                            ]}
                            value={environment}
                            onValueChange={(value) => setEnvironment(value as string)}
                          >
                            <SelectTrigger id="privilege-environment">
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              <SelectItem value="">
                                {m.access_privileges_environment_any()}
                              </SelectItem>
                              {environments.map((e) => (
                                <SelectItem key={e.slug} value={e.slug}>
                                  <bdi dir="ltr">{e.slug}</bdi>
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                        </Field>
                        <Field>
                          <FieldLabel
                            htmlFor="privilege-path"
                            hint={m.access_privileges_path_hint()}
                          >
                            {m.access_privileges_path_label()}
                          </FieldLabel>
                          <Input
                            id="privilege-path"
                            isMono
                            dir="ltr"
                            autoComplete="off"
                            spellCheck={false}
                            value={path}
                            onChange={(event) => setPath(event.target.value)}
                          />
                        </Field>
                      </>
                    )}
                  </>
                )}
                <DurationField id="privilege-duration" value={range} onChange={setRange} />
                <FieldError>{add.isError ? describeError(add.error) : null}</FieldError>
              </FieldGroup>
              <Button
                type="submit"
                variant="primary"
                isPending={add.isPending}
                isDisabled={!slug.trim() || parsed === null}
              >
                {m.access_privileges_submit()}
              </Button>
            </form>
          )}
        </SheetBody>
      </SheetContent>
    </Sheet>
  );
}
