import type { MemberKind, PrincipalType, UserStatus } from './enums';

// How one thing names another: the short shapes that stand for a person, a
// group or an identity beside something else, and the temporary fields every
// grant carries.

/** Who something is about: a user, an identity or a group, by id. */
export interface Subject<K extends MemberKind = MemberKind> {
  type: K;
  id: string;
}

/** A person or a machine identity, as the server names one. */
export type Principal = Subject<PrincipalType>;

/** How a user appears to anyone who is not an instance admin. */
export interface PersonRef {
  id: string;
  email: string;
  name: string;
  photoUrl: string | null;
  status: UserStatus;
}

/** A group, as much as it takes to name and link it. */
export interface GroupRef {
  id: string;
  slug: string;
  name: string;
}

/** A group named as the subject of something else (a membership, an instance
 * grant), with how many principals it holds. */
export interface GroupSubject extends GroupRef {
  memberCount: number;
}

/** What an identity looks like beside something else: no client id, no secret. */
export interface IdentityRef {
  id: string;
  name: string;
}

/**
 * The five temporary fields every grant carries (a role assignment, a
 * privilege, an instance privilege), and whether its window has closed. A
 * temporary grant carries the range it was granted for and the window the
 * server derived from it; `expired` is the server's answer, so nothing here
 * decides access from a clock.
 */
export interface TemporaryGrant {
  isTemporary: boolean;
  /** Empty on a grant that does not expire, never null. */
  temporaryMode: string;
  temporaryRange: string;
  temporaryAccessStartTime: string | null;
  temporaryAccessEndTime: string | null;
  expired: boolean;
}
