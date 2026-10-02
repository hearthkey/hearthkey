import { useCallback, useMemo, useState } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Button, Field, FieldError, FieldLabel, Input, Spinner } from '@/components/primitive';
import {
  PageHeader,
  RulesEditor,
  hasEmptyRule,
  isRuleError,
  ruleErrorOf,
} from '@/components/platform';
import { describeError, permissionsQueryOptions } from '@/lib/api';
import type { Rule } from '@/lib/api';
import { can } from '@/lib/can';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { m } from '@/paraglide/messages';
import {
  guardrailQueryOptions,
  guardrailsKey,
  organizationQueryOptions,
  updateGuardrail,
} from '@/ee/api';
import type { Guardrail, GuardrailAppliesTo } from '@/ee/api';
import { NeedsLicense } from '@/ee/components/LicenseNotice';
import { useLicensedGrowth } from '@/ee/lib/organization';
import { AppliesToField } from '../-components/PolicyTab';

/** The editor's tabs, as the address names them (`view`); absent is the rules. */
type GuardrailView = 'rules' | 'json';

/**
 * One guardrail, in the role editor's forbid-only mode: its name, slug and
 * description, whom it binds, and its rules, every one a forbid, as cards
 * and as JSON. The server refuses a rule that allows anything, pointing at
 * it. Changing a guardrail, loosening included, needs a licence in force.
 */
export const Route = createFileRoute('/admin/(ee)/organizations/$org/guardrails/$slug')({
  validateSearch: (search: Record<string, unknown>): { view?: GuardrailView } => ({
    view: search.view === 'json' ? 'json' : undefined,
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context, params }) =>
    Promise.all([
      context.queryClient.ensureQueryData(organizationQueryOptions(params.org)),
      context.queryClient.ensureQueryData(permissionsQueryOptions({ organization: params.org })),
      context.queryClient.ensureQueryData(guardrailQueryOptions(params.org, params.slug)),
    ]),
  pendingComponent: () => <Spinner className="text-accent" />,
  component: GuardrailRoute,
});

function GuardrailRoute() {
  const { org, slug } = Route.useParams();
  // Keyed on the guardrail, so opening another one starts from its own document.
  return <GuardrailEditor key={`${org}/${slug}`} org={org} slug={slug} />;
}

interface Draft {
  name: string;
  slug: string;
  description: string;
  appliesTo: GuardrailAppliesTo;
  rules: Rule[];
}

const draftOf = (g: Guardrail): Draft => ({
  name: g.name,
  slug: g.slug,
  description: g.description,
  appliesTo: g.appliesTo,
  rules: g.permissions,
});

const noEnvironments: string[] = [];

function GuardrailEditor({ org, slug }: { org: string; slug: string }) {
  const navigate = useNavigate();
  const moveTo = Route.useNavigate();
  const queryClient = useQueryClient();
  const view = Route.useSearch({ select: (search) => search.view }) ?? 'rules';
  const { data: organization } = useSuspenseQuery(organizationQueryOptions(org));
  const { data: guardrail } = useSuspenseQuery(guardrailQueryOptions(org, slug));
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions({ organization: org }));
  const growth = useLicensedGrowth();
  const mayEdit = growth && can(permissions.permissions, 'policy', 'edit');
  const [draft, setDraft] = useState<Draft>(() => draftOf(guardrail));
  const [jsonProblem, setJsonProblem] = useState<string | null>(null);
  const [revision, setRevision] = useState(0);
  const [isSaved, setIsSaved] = useState(false);
  const isDirty = JSON.stringify(draft) !== JSON.stringify(draftOf(guardrail));
  const canSave =
    isDirty &&
    !(view === 'json' && jsonProblem) &&
    !hasEmptyRule(draft.rules) &&
    draft.slug.trim() !== '';

  const change = useCallback((next: Partial<Draft>) => {
    setIsSaved(false);
    setDraft((d) => ({ ...d, ...next }));
  }, []);

  const save = useMutation({
    mutationFn: () =>
      updateGuardrail(org, slug, {
        name: draft.name.trim() || draft.slug.trim(),
        slug: draft.slug.trim(),
        description: draft.description,
        appliesTo: draft.appliesTo,
        permissions: draft.rules,
      }),
    onSuccess: async (updated) => {
      setIsSaved(true);
      queryClient.setQueryData(guardrailQueryOptions(org, updated.slug).queryKey, updated);
      if (updated.slug !== slug) {
        await navigate({
          to: '/admin/organizations/$org/guardrails/$slug',
          params: { org, slug: updated.slug },
          replace: true,
        });
      }
      await queryClient.invalidateQueries({ queryKey: guardrailsKey(org) });
    },
  });

  const discard = useCallback(() => {
    setDraft(draftOf(guardrail));
    setJsonProblem(null);
    setIsSaved(false);
    setRevision((n) => n + 1);
  }, [guardrail]);

  const crumbs: Crumb[] = useMemo(
    () => [
      { label: m.orgs_title(), onSelect: () => void navigate({ to: '/admin/organizations' }) },
      {
        label: <bdi>{organization.name}</bdi>,
        onSelect: () =>
          void navigate({
            to: '/admin/organizations/$org',
            params: { org },
            search: { tab: 'policy' },
          }),
      },
      { label: <bdi>{guardrail.name}</bdi> },
    ],
    [navigate, org, organization.name, guardrail.name],
  );
  const actions = useMemo(
    () =>
      mayEdit ? (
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
            {m.org_guardrail_save()}
          </Button>
        </>
      ) : null,
    [mayEdit, isDirty, canSave, save, discard],
  );
  useHeader(crumbs, actions);

  return (
    <section className="space-y-6">
      <PageHeader
        title={<bdi>{guardrail.name}</bdi>}
        description={guardrail.description || m.org_guardrail_intro()}
      />
      {!growth ? <NeedsLicense /> : null}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <Field>
          <FieldLabel htmlFor="guardrail-editor-name">{m.org_guardrails_column_name()}</FieldLabel>
          <Input
            id="guardrail-editor-name"
            dir="auto"
            autoComplete="off"
            disabled={!mayEdit}
            value={draft.name}
            onChange={(e) => change({ name: e.target.value })}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="guardrail-editor-slug">{m.orgs_field_slug()}</FieldLabel>
          <Input
            id="guardrail-editor-slug"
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
          <FieldLabel htmlFor="guardrail-editor-description">
            {m.orgs_field_description()}
          </FieldLabel>
          <Input
            id="guardrail-editor-description"
            dir="auto"
            autoComplete="off"
            disabled={!mayEdit}
            value={draft.description}
            onChange={(e) => change({ description: e.target.value })}
          />
        </Field>
      </div>
      <AppliesToField
        value={draft.appliesTo}
        isDisabled={!mayEdit}
        onChange={(appliesTo) => change({ appliesTo })}
      />
      <FieldError>
        {save.isError && !isRuleError(save.error) ? describeError(save.error) : null}
      </FieldError>
      <RulesEditor
        key={revision}
        rules={draft.rules}
        onChange={(rules) => change({ rules })}
        isEditable={mayEdit}
        isForbidOnly
        environments={noEnvironments}
        folderPaths={null}
        ruleError={(index) => ruleErrorOf(save.error, index)}
        view={view}
        onView={(next) => void moveTo({ search: { view: next === 'rules' ? undefined : next } })}
        onJsonProblem={setJsonProblem}
      />
      {isSaved && !isDirty ? (
        <p role="status" className="text-sm text-success">
          {m.org_guardrail_saved()}
        </p>
      ) : null}
    </section>
  );
}
