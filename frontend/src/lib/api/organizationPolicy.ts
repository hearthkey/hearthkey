import { queryOptions } from '@tanstack/react-query';
import { api, post, send } from './client';
import { fetchPage } from './paging';
import { organizationKey, organizationPath } from './scope';
import type {
  Guardrail,
  GuardrailRequest,
  OrganizationPolicy,
  PageAt,
  PatchPolicyRequest,
} from './types';

// An organization's policy: its two-step requirement, its session and token
// caps under the instance's ceilings, whether members from outside may be
// added, the built-in roles it hides, and its guardrails.

export const policyKey = (organization: string) => organizationKey(organization, 'policy');

export const organizationPolicyQueryOptions = (organization: string) =>
  queryOptions({
    queryKey: policyKey(organization),
    queryFn: () => api<OrganizationPolicy>(`${organizationPath(organization)}/policy`),
  });

/** Any of the settings; a duration sent as null goes back to the instance's value. */
export const updateOrganizationPolicy = (organization: string, input: PatchPolicyRequest) =>
  send<OrganizationPolicy>('PATCH', `${organizationPath(organization)}/policy`, input);

export const guardrailsKey = (organization: string) => organizationKey(organization, 'guardrails');

const guardrailPath = (organization: string, slug: string) =>
  `${organizationPath(organization)}/guardrails/${encodeURIComponent(slug)}`;

/** One page of the guardrails, by slug. */
export const guardrailPageQueryOptions = (
  organization: string,
  params: { search: string } & PageAt,
) =>
  queryOptions({
    queryKey: [...guardrailsKey(organization), params],
    queryFn: () =>
      fetchPage<Guardrail>(
        `${organizationPath(organization)}/guardrails`,
        'guardrails',
        { search: params.search },
        params,
      ),
  });

export const guardrailQueryOptions = (organization: string, slug: string) =>
  queryOptions({
    queryKey: [...guardrailsKey(organization), 'one', slug],
    queryFn: () => api<Guardrail>(guardrailPath(organization, slug)),
  });

export const createGuardrail = (organization: string, input: GuardrailRequest) =>
  post<Guardrail>(`${organizationPath(organization)}/guardrails`, input);

export const updateGuardrail = (organization: string, slug: string, input: GuardrailRequest) =>
  send<Guardrail>('PATCH', guardrailPath(organization, slug), input);

/** A reduction: allowed even while organizations are turned off. */
export const deleteGuardrail = (organization: string, slug: string) =>
  send<void>('DELETE', guardrailPath(organization, slug));
