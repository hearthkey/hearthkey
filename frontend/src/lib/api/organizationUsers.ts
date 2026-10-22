import { post } from './client';
import { organizationPath } from './scope';
import type { OrganizationInvite, OrganizationInviteRequest } from './types';

// An organization's people. Listing them and every action on an account go
// through the shared people calls in `@/lib/api` with the organization as
// their scope; inviting differs, because the person's role is the
// organization's, not the instance's.

/** Invites a new person the organization owns, with its role, its groups and its projects. */
export const inviteOrganizationUser = (organization: string, input: OrganizationInviteRequest) =>
  post<OrganizationInvite>(`${organizationPath(organization)}/users`, input);
