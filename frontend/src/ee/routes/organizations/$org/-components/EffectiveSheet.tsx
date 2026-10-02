import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useSuspenseQuery } from '@tanstack/react-query';
import { CheckIcon, XIcon } from 'lucide-react';
import {
  Button,
  Field,
  FieldError,
  FieldLabel,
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
} from '@/components/primitive';
import { MatchedRuleRow, PrincipalLabel } from '@/components/platform';
import { checkPermission, describeError, rolesQueryOptions } from '@/lib/api';
import type { Membership, OrganizationScope } from '@/lib/api';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';
import { memberName } from '@/routes/_project/access/-components/members';

/** What can be asked about at an organization, and what each takes. */
const questions: Record<string, string[]> = {
  organization: ['read', 'edit', 'delete'],
  member: ['read', 'create', 'edit', 'delete', 'grant-privileges'],
  identity: ['read', 'create', 'edit', 'delete', 'grant-privileges'],
  groups: ['read', 'create', 'edit', 'delete', 'grant-privileges'],
  project: ['create'],
  policy: ['read', 'edit'],
  role: ['read', 'create', 'edit', 'delete'],
};

const subjectName: Record<string, () => string> = {
  organization: () => m.org_effective_subject_organization(),
  member: () => m.org_effective_subject_member(),
  identity: () => m.org_effective_subject_identity(),
  groups: () => m.org_effective_subject_groups(),
  project: () => m.org_effective_subject_project(),
  policy: () => m.org_effective_subject_policy(),
  role: () => m.org_effective_subject_role(),
};

const actionName: Record<string, () => string> = {
  read: () => m.org_effective_action_read(),
  create: () => m.org_effective_action_create(),
  edit: () => m.org_effective_action_edit(),
  delete: () => m.org_effective_action_delete(),
  'grant-privileges': () => m.org_effective_action_grant(),
};

/**
 * What a member may do at the organization itself, and which rules decided
 * it, asked of the server: its organization role and its privileges there.
 * What it may do inside the organization's projects is each project's own
 * question, answered on that project's access page.
 */
export function EffectiveSheet({
  scope,
  membership,
  onClose,
}: {
  scope: OrganizationScope;
  membership: Membership;
  onClose: () => void;
}) {
  const { data: roles } = useSuspenseQuery(rolesQueryOptions(scope));
  const [subject, setSubject] = useState('organization');
  const [action, setAction] = useState('read');
  const check = useMutation({
    mutationFn: () => checkPermission(scope, { subject: membership.subject, on: subject, action }),
  });
  const answer = check.data;

  function submit(event: FormEvent) {
    event.preventDefault();
    check.mutate();
  }

  return (
    <Sheet open onOpenChange={(open) => !open && onClose()}>
      <SheetContent initialFocus="panel">
        <SheetHeader>
          <SheetTitle>
            <PrincipalLabel
              kind={membership.subject.type}
              name={memberName(membership)}
              photoUrl={membership.user?.photoUrl}
              status={membership.user?.status}
            />
          </SheetTitle>
          <SheetDescription>{m.org_effective_description()}</SheetDescription>
        </SheetHeader>
        <SheetBody className="space-y-5">
          <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
            <Field className="min-w-40 flex-1">
              <FieldLabel htmlFor="org-effective-subject">{m.org_effective_subject()}</FieldLabel>
              <Select
                items={Object.keys(questions).map((value) => ({
                  value,
                  label: subjectName[value]!(),
                }))}
                value={subject}
                onValueChange={(value) => {
                  setSubject(value as string);
                  if (!questions[value as string]!.includes(action)) {
                    setAction(questions[value as string]![0]!);
                  }
                }}
              >
                <SelectTrigger id="org-effective-subject">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {Object.keys(questions).map((value) => (
                    <SelectItem key={value} value={value}>
                      {subjectName[value]!()}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <Field className="min-w-36 flex-1">
              <FieldLabel htmlFor="org-effective-action">{m.access_effective_action()}</FieldLabel>
              <Select
                items={questions[subject]!.map((value) => ({ value, label: actionName[value]!() }))}
                value={action}
                onValueChange={(value) => setAction(value as string)}
              >
                <SelectTrigger id="org-effective-action">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {questions[subject]!.map((value) => (
                    <SelectItem key={value} value={value}>
                      {actionName[value]!()}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <Button type="submit" isPending={check.isPending}>
              {m.access_effective_check()}
            </Button>
          </form>
          <FieldError>{check.isError ? describeError(check.error) : null}</FieldError>
          {answer ? (
            <div className="space-y-3">
              <p
                role="status"
                className={cn(
                  'flex items-center gap-2 text-[15px] font-semibold',
                  answer.allowed ? 'text-success' : 'text-danger',
                )}
              >
                {answer.allowed ? <CheckIcon className="size-4" /> : <XIcon className="size-4" />}
                {answer.allowed ? m.access_effective_allowed() : m.access_effective_denied()}
                <span className="font-normal text-accent">
                  {answer.reason === 'forbidden'
                    ? m.access_effective_reason_forbidden()
                    : answer.reason === 'allowed'
                      ? m.access_effective_reason_allowed()
                      : m.access_effective_reason_no_rule()}
                </span>
              </p>
              {answer.matched.length === 0 ? (
                <p className="text-sm text-accent">{m.access_effective_no_match()}</p>
              ) : (
                <ul className="space-y-2">
                  {answer.matched.map((matched, index) => (
                    <MatchedRuleRow key={index} matched={matched} roles={roles} />
                  ))}
                </ul>
              )}
            </div>
          ) : null}
        </SheetBody>
      </SheetContent>
    </Sheet>
  );
}
