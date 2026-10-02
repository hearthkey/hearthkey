import { useCallback, useMemo, useState } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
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
  TabsList,
  TabsPanel,
  TabsTab,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
  Tabs,
  TextArea,
} from '@/components/primitive';
import { PageHeader, RoleCards, RoleDialog, RuleCard } from '@/components/platform';
import type { RoleDraft } from '@/components/platform';
import {
  ApiError,
  createRole,
  describeError,
  permissionsQueryOptions,
  projectQueryOptions,
  roleAssigneesQueryOptions,
  roleGlobFoldersQueryOptions,
  roleQueryOptions,
  rolesKey,
  rolesQueryOptions,
  updateRole,
} from '@/lib/api';
import type { Role, RoleAssignee, Rule } from '@/lib/api';
import { can } from '@/lib/can';
import { fullTime } from '@/lib/format';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { requireProjectAccess } from '@/lib/project';
import { formatDocument, newRule, parseDocument, subjectSpec, actionsOf } from '@/lib/permissions';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

/**
 * One role, opened from the Roles tab of the access page: editable when it is
 * custom and the caller may edit roles, read-only otherwise. The role list is
 * loaded too, because a save from here invalidates the same key the tab reads.
 */
/** The editor's tabs, as the address names them (`view`); absent is the rules. */
type RoleView = 'rules' | 'json' | 'assigned';
const roleViews: RoleView[] = ['rules', 'json', 'assigned'];

export const Route = createFileRoute('/_project/access_/roles/$slug')({
  // The open tab is the address, so a reload or a link lands on it.
  validateSearch: (search: Record<string, unknown>): { view?: RoleView } => ({
    view: roleViews.find((v) => v === search.view),
  }),
  loaderDeps: ({ search }) => ({ project: search.project }),
  beforeLoad: ({ context }) =>
    requireProjectAccess(context.queryClient, context.project, 'role', 'read'),
  loader: async ({ context, params }) => {
    await Promise.all([
      context.queryClient.ensureQueryData(rolesQueryOptions(context.project)),
      context.queryClient.ensureQueryData(projectQueryOptions(context.project)),
      context.queryClient.ensureQueryData(roleQueryOptions(context.project, params.slug)),
      // The glob fields check themselves against the project's real folders.
      // Advisory only, so a failure here is not the page's failure.
      context.queryClient.prefetchQuery(roleGlobFoldersQueryOptions(context.project)),
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: RoleEditorRoute,
});

function RoleEditorRoute() {
  const { slug } = Route.useParams();
  const { project } = Route.useRouteContext();
  // Keyed on the role, so opening another one starts from its own document.
  return <RoleEditor key={`${project}/${slug}`} project={project} slug={slug} />;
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

function RoleEditor({ project, slug }: { project: string; slug: string }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { data: role } = useSuspenseQuery(roleQueryOptions(project, slug));
  const { data: projectRow } = useSuspenseQuery(projectQueryOptions(project));
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(project));
  // An organization's role is read here and changed in the organization.
  const fromOrganization = role.scope === 'organization';
  const mayEdit =
    !role.builtIn && !fromOrganization && can(permissions.permissions, 'role', 'edit');
  const mayCreate = can(permissions.permissions, 'role', 'create');

  const environments = useMemo(
    () => projectRow.environments.map((e) => e.slug),
    [projectRow.environments],
  );
  const folders = useQuery({ ...roleGlobFoldersQueryOptions(project), retry: false });
  const folderPaths = useMemo(
    () => (folders.data ? [...folders.data].sort() : null),
    [folders.data],
  );

  const [draft, setDraft] = useState<Draft>(() => draftOf(role));
  const view = Route.useSearch({ select: (search) => search.view });
  const tab: RoleView = view ?? 'rules';
  const moveTo = Route.useNavigate();
  // The document as text, while the JSON tab is the one being edited.
  const [json, setJson] = useState<string | null>(null);
  const [jsonProblem, setJsonProblem] = useState<string | null>(null);
  const [isSaved, setIsSaved] = useState(false);
  const [isDuplicating, setIsDuplicating] = useState(false);

  const saved = draftOf(role);
  const isDirty = JSON.stringify(draft) !== JSON.stringify(saved);
  // A rule the cards understand with nothing ticked would be refused; one the
  // cards do not understand is somebody else's and is sent back untouched.
  const hasEmptyRule = draft.rules.some(
    (r) => subjectSpec(r.subject) !== undefined && actionsOf(r).length === 0,
  );
  const canSave =
    isDirty &&
    !jsonProblem &&
    !hasEmptyRule &&
    draft.name.trim() !== '' &&
    draft.slug.trim() !== '';

  const change = useCallback((next: Partial<Draft>) => {
    setIsSaved(false);
    setDraft((d) => ({ ...d, ...next }));
  }, []);

  const save = useMutation({
    mutationFn: () =>
      updateRole(project, slug, {
        name: draft.name.trim(),
        slug: draft.slug.trim(),
        description: draft.description,
        permissions: draft.rules,
      }),
    onSuccess: async (updated) => {
      setIsSaved(true);
      if (updated.slug === slug) {
        await queryClient.invalidateQueries({ queryKey: rolesKey(project) });
        return;
      }
      // The slug is the address: move there before the old query refetches
      // into a role that no longer answers.
      queryClient.setQueryData([...rolesKey(project), updated.slug], updated);
      await navigate({
        to: '/access/roles/$slug',
        params: { slug: updated.slug },
        replace: true,
      });
      queryClient.removeQueries({ queryKey: [...rolesKey(project), slug] });
      await queryClient.invalidateQueries({ queryKey: rolesKey(project) });
    },
  });

  const duplicate = useMutation({
    mutationFn: (input: RoleDraft) => createRole(project, { ...input, permissions: draft.rules }),
    onSuccess: async (created) => {
      await queryClient.invalidateQueries({ queryKey: rolesKey(project) });
      setIsDuplicating(false);
      await navigate({
        to: '/access/roles/$slug',
        params: { slug: created.slug },
      });
    },
  });

  const discard = useCallback(() => {
    setDraft(draftOf(role));
    setJson(null);
    setJsonProblem(null);
    setIsSaved(false);
  }, [role]);

  const crumbs: Crumb[] = useMemo(
    () => [
      {
        label: m.access_title(),
        onSelect: () =>
          void navigate({
            to: '/access',
            search: { tab: 'roles' },
          }),
      },
      { label: <bdi>{role.name}</bdi> },
    ],
    [navigate, role.name],
  );
  const actions = useMemo(() => {
    if (!mayEdit) {
      return mayCreate && (role.builtIn || fromOrganization) ? (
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
  }, [mayEdit, mayCreate, role.builtIn, fromOrganization, isDirty, canSave, save, discard]);
  useHeader(crumbs, actions);

  // Leaving the JSON tab by the address (Back, a link) rather than its own
  // tab list: the text it was holding goes, and the rules it last parsed stay.
  if (tab !== 'json' && json !== null) {
    setJson(null);
    setJsonProblem(null);
  }

  /**
   * Moving between tabs, a history entry each, so Back returns to the one
   * before. The JSON tab keeps the caller until its text parses.
   */
  function chooseTab(next: string) {
    const view = roleViews.find((v) => v === next);
    if (!view || view === tab) return;
    if (tab === 'json' && jsonProblem) return;
    void moveTo({ search: { view: view === 'rules' ? undefined : view } });
  }

  function changeJson(text: string) {
    setIsSaved(false);
    setJson(text);
    const parsed = parseDocument(text);
    if (!parsed.ok) {
      setJsonProblem(
        parsed.reason === 'malformed' ? m.roles_json_invalid() : m.roles_json_not_a_list(),
      );
      return;
    }
    setJsonProblem(null);
    setDraft((d) => ({ ...d, rules: parsed.rules }));
  }

  /** What the server said about one rule, when it pointed at one. */
  function ruleError(index: number): string | null {
    const error = save.error;
    if (!(error instanceof ApiError) || error.code !== 'permissions_invalid') return null;
    return error.params.index === index ? describeError(error) : null;
  }
  const isRuleError =
    save.error instanceof ApiError &&
    save.error.code === 'permissions_invalid' &&
    typeof save.error.params.index === 'number';

  return (
    <section className="space-y-6">
      <PageHeader title={<bdi>{role.name}</bdi>} description={role.description || undefined}>
        {role.builtIn ? <Badge variant="shaded">{m.roles_built_in_badge()}</Badge> : null}
      </PageHeader>

      {role.builtIn ? (
        <p className="max-w-3xl text-sm leading-relaxed text-accent">{m.roles_built_in_note()}</p>
      ) : fromOrganization ? (
        <p className="max-w-3xl text-sm leading-relaxed text-accent">
          <Rich
            text={m.roles_organization_note({ organization: role.organization?.name ?? '' })}
            tags={{ org: (s) => s }}
          />
        </p>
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
      <FieldError>{save.isError && !isRuleError ? describeError(save.error) : null}</FieldError>

      <Tabs value={tab} onValueChange={(v) => chooseTab(String(v))}>
        <TabsList>
          <TabsTab value="rules" count={draft.rules.length}>
            {m.roles_tab_rules()}
          </TabsTab>
          <TabsTab value="json">{m.roles_tab_json()}</TabsTab>
          {/* A built-in's assignedCount is always 0 (nothing counts a slug that
              lives in code), so it gets no count badge, only custom roles do. */}
          <TabsTab value="assigned" count={role.builtIn ? undefined : role.assignedCount}>
            {m.roles_tab_assigned()}
          </TabsTab>
        </TabsList>

        <TabsPanel value="rules" className="space-y-4">
          {mayEdit ? (
            <>
              <ul aria-label={m.roles_tab_rules()} className="flex flex-col gap-3">
                {draft.rules.map((rule, index) => (
                  <RuleCard
                    key={index}
                    rule={rule}
                    index={index}
                    environments={environments}
                    folderPaths={folderPaths}
                    error={ruleError(index)}
                    onChange={(next) =>
                      change({ rules: draft.rules.map((r, i) => (i === index ? next : r)) })
                    }
                    onRemove={() => change({ rules: draft.rules.filter((_, i) => i !== index) })}
                  />
                ))}
              </ul>
              {draft.rules.length === 0 ? (
                <p className="text-sm text-accent">{m.roles_rules_empty()}</p>
              ) : null}
              <Button onClick={() => change({ rules: [...draft.rules, newRule()] })}>
                <PlusIcon />
                {m.roles_add_rule()}
              </Button>
            </>
          ) : (
            <RoleCards
              permissions={draft.rules}
              environments={environments}
              folderPaths={folderPaths}
            />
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
            readOnly={!mayEdit}
            value={json ?? formatDocument(draft.rules)}
            onChange={(e) => changeJson(e.target.value)}
          />
          <FieldError>{jsonProblem}</FieldError>
        </TabsPanel>

        <TabsPanel value="assigned">
          {tab === 'assigned' ? <AssignedTo project={project} slug={slug} /> : null}
        </TabsPanel>
      </Tabs>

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
function AssignedTo({ project, slug }: { project: string; slug: string }) {
  const assignees = useQuery(roleAssigneesQueryOptions(project, slug));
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
