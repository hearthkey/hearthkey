import { useCallback, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { CopyIcon, PlusIcon } from 'lucide-react';
import {
  Badge,
  Button,
  Field,
  FieldError,
  FieldLabel,
  Input,
  Spinner,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
  Tabs,
  TabsList,
  TabsPanel,
  TabsTab,
  TextArea,
} from '@/components/primitive';
import {
  ApiError,
  createRole,
  describeError,
  roleAssigneesQueryOptions,
  roleQueryOptions,
  rolesKey,
  updateRole,
} from '@/lib/api';
import type { AccessScope, Role, RoleAssignee, Rule } from '@/lib/api';
import { fullTime } from '@/lib/format';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { actionsOf, formatDocument, newRule, parseDocument, subjectSpec } from '@/lib/permissions';
import { m } from '@/paraglide/messages';
import { PageHeader } from '../PageHeader';
import { RoleDialog } from '../RoleDialog';
import { RoleCards, RuleCard } from '../RuleCard';
import type { RoleDraft } from '../RoleDialog';

/** The editor's tabs, as the address names them (`view`); absent is the rules. */
export type RoleView = 'rules' | 'json' | 'assigned';
export const roleViews: RoleView[] = ['rules', 'json', 'assigned'];

/** The rules of a document and the JSON beside them; `assigned` is the role editor's own. */
type RulesView = 'rules' | 'json';

export interface RulesEditorProps {
  rules: Rule[];
  onChange: (rules: Rule[]) => void;
  isEditable: boolean;
  /** The environment slugs the environment condition offers. */
  environments: string[];
  /** Every folder path a path glob is checked against; null when unknown. */
  folderPaths: string[] | null;
  /** What the server said about one rule, by its index. */
  ruleError?: (index: number) => string | null;
  /** Every rule is a forbid: a guardrail's document. */
  isForbidOnly?: boolean;
  /** The open tab; another tab's name keeps neither of these open. */
  view: string;
  onView: (view: RulesView) => void;
  /** Whether the JSON text parses; while it does not, nothing may be saved. */
  onJsonProblem: (problem: string | null) => void;
  /** Tabs after these two (the role editor's Assigned to). */
  extraTabs?: { value: string; label: string; count?: number; content: ReactNode }[];
  onExtraView?: (view: string) => void;
}

/**
 * A permission document, edited as cards and as JSON: one piece of state, so
 * either shows what the other did. The JSON tab keeps the caller until its
 * text parses; leaving it by the address drops text that does not parse and
 * keeps the rules it last parsed. A rule whose subject is unknown renders as
 * its own JSON and is passed through untouched.
 */
export function RulesEditor({
  rules,
  onChange,
  isEditable,
  environments,
  folderPaths,
  ruleError = () => null,
  isForbidOnly = false,
  view,
  onView,
  onJsonProblem,
  extraTabs = [],
  onExtraView,
}: RulesEditorProps) {
  // The document as text, while the JSON tab is the one being edited.
  const [json, setJson] = useState<string | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const setJsonProblem = (next: string | null) => {
    setProblem(next);
    onJsonProblem(next);
  };

  // Leaving the JSON tab by the address (Back, a link) rather than its own
  // tab list: the text it was holding goes, and the rules it last parsed stay.
  if (view !== 'json' && json !== null) {
    setJson(null);
    setProblem(null);
  }

  function choose(next: string) {
    if (next === view) return;
    if (view === 'json' && problem) return;
    if (next === 'rules' || next === 'json') onView(next);
    else onExtraView?.(next);
  }

  function changeJson(text: string) {
    setJson(text);
    const parsed = parseDocument(text);
    if (!parsed.ok) {
      setJsonProblem(
        parsed.reason === 'malformed' ? m.roles_json_invalid() : m.roles_json_not_a_list(),
      );
      return;
    }
    setJsonProblem(null);
    onChange(parsed.rules);
  }

  return (
    <Tabs value={view} onValueChange={(v) => choose(String(v))}>
      <TabsList>
        <TabsTab value="rules" count={rules.length}>
          {m.roles_tab_rules()}
        </TabsTab>
        <TabsTab value="json">{m.roles_tab_json()}</TabsTab>
        {extraTabs.map((tab) => (
          <TabsTab key={tab.value} value={tab.value} count={tab.count}>
            {tab.label}
          </TabsTab>
        ))}
      </TabsList>

      <TabsPanel value="rules" className="space-y-4">
        {isForbidOnly ? (
          <p className="max-w-3xl text-sm leading-relaxed text-accent">
            {m.roles_forbid_only_note()}
          </p>
        ) : null}
        {isEditable ? (
          <>
            <ul aria-label={m.roles_tab_rules()} className="flex flex-col gap-3">
              {rules.map((rule, index) => (
                <RuleCard
                  key={index}
                  rule={rule}
                  index={index}
                  environments={environments}
                  folderPaths={folderPaths}
                  isForbidOnly={isForbidOnly}
                  error={ruleError(index)}
                  onChange={(next) => onChange(rules.map((r, i) => (i === index ? next : r)))}
                  onRemove={() => onChange(rules.filter((_, i) => i !== index))}
                />
              ))}
            </ul>
            {rules.length === 0 ? (
              <p className="text-sm text-accent">{m.roles_rules_empty()}</p>
            ) : null}
            <Button
              onClick={() =>
                onChange([...rules, isForbidOnly ? { ...newRule(), inverted: true } : newRule()])
              }
            >
              <PlusIcon />
              {m.roles_add_rule()}
            </Button>
          </>
        ) : (
          <RoleCards permissions={rules} environments={environments} folderPaths={folderPaths} />
        )}
      </TabsPanel>

      <TabsPanel value="json" className="space-y-2">
        <p className="max-w-3xl text-sm leading-relaxed text-accent">{m.roles_json_hint()}</p>
        <TextArea
          aria-label={m.roles_tab_json()}
          dir="ltr"
          isMono
          spellCheck={false}
          rows={18}
          readOnly={!isEditable}
          value={json ?? formatDocument(rules)}
          onChange={(e) => changeJson(e.target.value)}
        />
        <FieldError>{problem}</FieldError>
      </TabsPanel>

      {extraTabs.map((tab) => (
        <TabsPanel key={tab.value} value={tab.value}>
          {view === tab.value ? tab.content : null}
        </TabsPanel>
      ))}
    </Tabs>
  );
}

/** The document and the three fields above it, as they are being edited. */
interface Draft {
  name: string;
  slug: string;
  description: string;
  rules: Rule[];
}

const draftOf = (role: Role): Draft => ({
  name: role.name,
  slug: role.slug,
  description: role.description,
  rules: role.permissions,
});

/** Whether a document can be sent: every rule the cards understand names an action. */
export const hasEmptyRule = (rules: Rule[]) =>
  rules.some((r) => subjectSpec(r.subject) !== undefined && actionsOf(r).length === 0);

/** What the server said about one rule of a document, when it pointed at one. */
export function ruleErrorOf(error: unknown, index: number): string | null {
  if (!(error instanceof ApiError)) return null;
  if (error.code !== 'permissions_invalid' && error.code !== 'guardrail_allows') return null;
  return error.params.index === index ? describeError(error) : null;
}

/** Whether an error is about one rule, which its card then shows. */
export const isRuleError = (error: unknown) =>
  error instanceof ApiError &&
  (error.code === 'permissions_invalid' || error.code === 'guardrail_allows') &&
  typeof error.params.index === 'number';

export interface RoleEditorProps {
  /** Where the role is: a project, or an organization whose custom roles its projects use. */
  scope: AccessScope;
  slug: string;
  environments: string[];
  folderPaths: string[] | null;
  /** Whether the caller may change this role, and make new ones. */
  mayEdit: boolean;
  mayCreate: boolean;
  view: RoleView;
  onView: (view: RoleView) => void;
  /** The header's path, ending at the page the editor was opened from; the role follows. */
  crumbs: Crumb[];
  /** After a save changed the slug: move to its new address (replacing). */
  onRenamed: (slug: string) => Promise<unknown>;
  /** After Duplicate made one: open it. */
  onCreated: (slug: string) => Promise<unknown>;
  /** A line under the title: why it is read-only, where it comes from. */
  note?: ReactNode;
  /** Which read-only roles Duplicate offers to start from; the built-ins when left out. */
  isDuplicable?: (role: Role) => boolean;
}

/**
 * One role: its name, slug and description, its document as cards and as
 * JSON, and who holds it. Editable when it is custom and the caller may edit
 * roles, read-only otherwise; Duplicate starts a custom role from one that
 * is read-only. Save and Discard sit in the header's action slot.
 */
export function RoleEditor({
  scope,
  slug,
  environments,
  folderPaths,
  mayEdit,
  mayCreate,
  view,
  onView,
  crumbs: path,
  onRenamed,
  onCreated,
  note,
  isDuplicable = (r) => r.builtIn,
}: RoleEditorProps) {
  const queryClient = useQueryClient();
  const { data: role } = useSuspenseQuery(roleQueryOptions(scope, slug));
  const [draft, setDraft] = useState<Draft>(() => draftOf(role));
  const [jsonProblem, setJsonProblem] = useState<string | null>(null);
  const [isSaved, setIsSaved] = useState(false);
  const [isDuplicating, setIsDuplicating] = useState(false);
  // Bumped by Discard, so the document's editor drops any text it holds too.
  const [revision, setRevision] = useState(0);

  const saved = draftOf(role);
  const isDirty = JSON.stringify(draft) !== JSON.stringify(saved);
  // A rule the cards understand with nothing ticked would be refused; one the
  // cards do not understand is somebody else's and is sent back untouched.
  // Text that does not parse holds the JSON tab; leaving it drops the text.
  const canSave =
    isDirty &&
    !(view === 'json' && jsonProblem) &&
    !hasEmptyRule(draft.rules) &&
    draft.name.trim() !== '' &&
    draft.slug.trim() !== '';

  const change = useCallback((next: Partial<Draft>) => {
    setIsSaved(false);
    setDraft((d) => ({ ...d, ...next }));
  }, []);

  const save = useMutation({
    mutationFn: () =>
      updateRole(scope, slug, {
        name: draft.name.trim(),
        slug: draft.slug.trim(),
        description: draft.description,
        permissions: draft.rules,
      }),
    onSuccess: async (updated) => {
      setIsSaved(true);
      if (updated.slug === slug) {
        await queryClient.invalidateQueries({ queryKey: rolesKey(scope) });
        return;
      }
      // The slug is the address: move there before the old query refetches
      // into a role that no longer answers.
      queryClient.setQueryData([...rolesKey(scope), updated.slug], updated);
      await onRenamed(updated.slug);
      queryClient.removeQueries({ queryKey: [...rolesKey(scope), slug] });
      await queryClient.invalidateQueries({ queryKey: rolesKey(scope) });
    },
  });

  const duplicate = useMutation({
    mutationFn: (input: RoleDraft) => createRole(scope, { ...input, permissions: draft.rules }),
    onSuccess: async (created) => {
      await queryClient.invalidateQueries({ queryKey: rolesKey(scope) });
      setIsDuplicating(false);
      await onCreated(created.slug);
    },
  });

  const discard = useCallback(() => {
    setDraft(draftOf(role));
    setJsonProblem(null);
    setIsSaved(false);
    setRevision((n) => n + 1);
  }, [role]);

  const crumbs: Crumb[] = useMemo(
    () => [...path, { label: <bdi>{role.name}</bdi> }],
    [path, role.name],
  );
  const actions = useMemo(() => {
    if (!mayEdit) {
      return mayCreate && isDuplicable(role) ? (
        <Button onClick={() => setIsDuplicating(true)}>
          <CopyIcon />
          {m.roles_duplicate()}
        </Button>
      ) : null;
    }
    return (
      <>
        <Button variant="ghost" isDisabled={!isDirty || save.isPending} onClick={discard}>
          {m.roles_discard()}
        </Button>
        <Button
          variant="primary"
          isDisabled={!canSave}
          isPending={save.isPending}
          onClick={() => save.mutate()}
        >
          {m.roles_save()}
        </Button>
      </>
    );
  }, [mayEdit, mayCreate, isDuplicable, role, isDirty, canSave, save, discard]);
  useHeader(crumbs, actions);

  return (
    <section className="space-y-6">
      <PageHeader title={<bdi>{role.name}</bdi>} description={role.description || undefined}>
        {role.builtIn ? <Badge variant="shaded">{m.roles_built_in_badge()}</Badge> : null}
      </PageHeader>

      {note ? (
        <p className="max-w-3xl text-sm leading-relaxed text-accent">{note}</p>
      ) : role.builtIn ? (
        <p className="max-w-3xl text-sm leading-relaxed text-accent">{m.roles_built_in_note()}</p>
      ) : null}

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <Field>
          <FieldLabel htmlFor="role-editor-name">{m.roles_field_name()}</FieldLabel>
          <Input
            id="role-editor-name"
            dir="auto"
            autoComplete="off"
            disabled={!mayEdit}
            value={draft.name}
            onChange={(e) => change({ name: e.target.value })}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="role-editor-slug">{m.roles_field_slug()}</FieldLabel>
          <Input
            id="role-editor-slug"
            isMono
            dir="ltr"
            spellCheck={false}
            autoComplete="off"
            disabled={!mayEdit}
            value={draft.slug}
            onChange={(e) => change({ slug: e.target.value })}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="role-editor-description">{m.roles_field_description()}</FieldLabel>
          <Input
            id="role-editor-description"
            dir="auto"
            autoComplete="off"
            disabled={!mayEdit}
            value={draft.description}
            onChange={(e) => change({ description: e.target.value })}
          />
        </Field>
      </div>

      {/* The JSON tab keeps its own problem under the text it is about. */}
      <FieldError>
        {save.isError && !isRuleError(save.error) ? describeError(save.error) : null}
      </FieldError>

      <RulesEditor
        key={revision}
        rules={draft.rules}
        onChange={(rules) => change({ rules })}
        isEditable={mayEdit}
        environments={environments}
        folderPaths={folderPaths}
        ruleError={(index) => ruleErrorOf(save.error, index)}
        view={view}
        onView={onView}
        onJsonProblem={setJsonProblem}
        onExtraView={(next) => onView(next as RoleView)}
        extraTabs={[
          {
            value: 'assigned',
            label: m.roles_tab_assigned(),
            // A built-in's assignedCount is always 0 (nothing counts a slug that
            // lives in code), so it gets no count badge, only custom roles do.
            count: role.builtIn ? undefined : role.assignedCount,
            content: <AssignedTo scope={scope} slug={slug} />,
          },
        ]}
      />

      {isSaved && !isDirty ? (
        <p role="status" className="text-sm text-success">
          {m.roles_saved()}
        </p>
      ) : null}

      <RoleDialog
        isOpen={isDuplicating}
        onOpenChange={setIsDuplicating}
        from={role}
        isPending={duplicate.isPending}
        error={duplicate.error}
        onSubmit={(input) => duplicate.mutate(input)}
      />
    </section>
  );
}

/** Who holds this role: the memberships that name it, temporary ones marked. */
function AssignedTo({ scope, slug }: { scope: AccessScope; slug: string }) {
  const assignees = useQuery(roleAssigneesQueryOptions(scope, slug));
  if (assignees.isPending) return <Spinner className="text-accent" />;
  if (assignees.isError) return <FieldError>{describeError(assignees.error)}</FieldError>;
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{m.roles_assigned_column_holder()}</TableHead>
          <TableHead>{m.roles_assigned_column_kind()}</TableHead>
          <TableHead>{m.roles_assigned_column_until()}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {assignees.data.length === 0 ? (
          <TableEmpty colSpan={3}>{m.roles_assigned_empty()}</TableEmpty>
        ) : (
          assignees.data.map((a, index) => (
            <TableRow key={`${a.id}-${index}`}>
              <TableCell>
                <bdi>{a.name}</bdi>
              </TableCell>
              <TableCell className="text-label">{kindName(a.kind)}</TableCell>
              <TableCell className="whitespace-nowrap text-label">
                {a.expired ? (
                  <Badge variant="warning">{m.roles_assigned_expired()}</Badge>
                ) : a.endsAt ? (
                  <time dateTime={a.endsAt}>{fullTime(a.endsAt)}</time>
                ) : (
                  m.roles_assigned_permanent()
                )}
              </TableCell>
            </TableRow>
          ))
        )}
      </TableBody>
    </Table>
  );
}

function kindName(kind: RoleAssignee['kind']): string {
  if (kind === 'identity') return m.roles_assigned_kind_identity();
  if (kind === 'group') return m.roles_assigned_kind_group();
  return m.roles_assigned_kind_user();
}
