/**
 * Who invited the person at this link and until when it works: enough to
 * greet them before they have typed anything. `GET /invitations/{token}`
 * answers `invitation_invalid` for a token that is used, superseded or
 * expired, worded the same as any other reason a link stopped working.
 */
export interface Invitation {
  email: string;
  invitedByName: string;
  expiresAt: string;
}

/** The account an invitation becomes. `cookie` is added by the call, as on every sign-in. */
export interface AcceptInvitationRequest {
  firstName: string;
  lastName: string;
  password: string;
}
