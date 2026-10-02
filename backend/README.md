# Hearthkey server

<p>
  <img alt="Hearthkey" src="assets/brand/hearthkey-banner.svg" height="112">
</p>

The Hearthkey API server. Go, [chi](https://github.com/go-chi/chi) for routing, [pgx](https://github.com/jackc/pgx) for PostgreSQL, [goose](https://github.com/pressly/goose) for embedded SQL migrations, `log/slog` for logging.

Hearthkey is self-hosted secrets management; the web UI lives in [hearthkey/hearthkey-frontend](https://src.rnda.dev/hearthkey/hearthkey-frontend) and the CLI in [hearthkey/hearthkey-cli](https://src.rnda.dev/hearthkey/hearthkey-cli).

## Layout

```
cmd/hearthkey-server/   entry point: flags, signals, graceful shutdown; the one place the enterprise tree is wired in
ee/                     enterprise code under its own proprietary licence (ee/LICENSE); no package outside it imports it
ee/license/             the licence client: lease verification, check-in, states, the named feature checks
ee/cmd/hearthkey-dev-license/  a stand-in licence service for development only (see Licence)
ee/organizations/       the organization layer: organizations, their policy, the door at their projects, placing and moving projects and identities, transfers
ee/server/              the /organizations routes (their people, identities and groups among them) and the three :transfer routes, mounted into the open router as an internal/server Extension
internal/api/           every request body and response of the HTTP API and the functions that build them, one file per area
internal/audit/         audit sink: every write is an event naming the actor, the project, the environment and the key; the log sink is the one implementation
internal/auth/          Argon2id passwords, bearer tokens, login rate limit, setup/login/logout/password change, the account lifecycle (invitations, single-use links, disabling, deleting and the instance role) and the account itself: profile, language, a confirmed change of address, and the session list
internal/config/        HEARTHKEY_* environment loading and validation
internal/crypto/        AES-256-GCM envelope (nonce ‖ ciphertext ‖ tag)
internal/db/            pgx pool, goose migrations (migrations/*.sql are embedded)
internal/httpx/         JSON response and error envelope helpers
internal/kms/           data keys: generated on first start, wrapped under the root key, unwrapped into memory
internal/license/       the licence seam: named feature checks, the licence page's interface, and the community answer
internal/logging/       slog setup
internal/mail/          mail.Mailer: renders one of seven templates and sends through SMTP (HEARTHKEY_SMTP_HOST set) or the log; links come from mail.Links, never a request
internal/metrics/       OpenTelemetry metrics with the Prometheus exporter, served on HEARTHKEY_METRICS_ADDR only
internal/model/         one domain type per concept (the schema's rows, memberships, grants and their temporary window), key, slug, name and glob validation
internal/organizations/ the organization seam: what the open server asks of organizations, their error codes, and the community answer
internal/projects/      projects and environments: slugs, the environment order, and the {project}/{env} lookup every secret route starts from
internal/secrets/       secrets service: one environment's secrets, scope, seal and open values, one audit event per write
internal/server/        router, middleware, handlers and route authorisation
internal/store/         all SQL; the environment check and the caller's rules are part of the queries
internal/telemetry/     telemetry reporter: no-op by default, or log the payload; one start-up version ping
internal/testdb/        throwaway database for tests (imported by test files only)
internal/version/       build info set via -ldflags
internal/web/           serves the embedded web UI (dist/) or a placeholder page
```

Everything under `ee/` is proprietary, under `ee/LICENSE`; the rest of the repository is not. The open packages define the interfaces a licensed feature plugs into, with community implementations that answer no, and `cmd/hearthkey-server` wires the enterprise ones in; a test in `ee/` fails if any other package imports the tree. Outside contributions to `ee/` need a signed contributor licence agreement (see `CONTRIBUTING.md`).

## Run

Requires Go 1.26+ and Docker.

```sh
make env      # .env, mode 0600, with a fresh root encryption key and database password
make db       # PostgreSQL 18 in Docker, on 127.0.0.1:5432 only
make run      # migrates, then listens on :8080
```

`make help` lists the rest (build, image, test, lint, migrate, psql, db-reset).

**Upgrading a development database.** A sealed value is now bound to the secret's id and version rather than to its key name, and there is one scheme and no conversion: values written by an earlier build cannot be opened by this one. Nothing is released, so nothing migrates; reset the database and write them again with `make db-reset`, then `make db` and `make run`.

**Organizations in development.** `make dev-license` runs a stand-in licence service and `make run-licensed` (in a second terminal) a server licensed by it, so the enterprise features can be exercised; see the end of the Licence section. Both are for development only.

`make test` runs the unit tests. `make test-db` also runs the migration and schema tests against a throwaway `hearthkey_test` database in the Docker Postgres; they drop and recreate its schema, so `HEARTHKEY_TEST_DATABASE_URL` must never point at real data.

## API

Everything is under `/api/v1`, JSON in and out, camelCase fields, timestamps as RFC 3339 in UTC with millisecond precision. Every API response carries `Cache-Control: no-store`, so values and tokens never sit in a browser or proxy cache; the one exception is a profile photo, whose URL carries the version of the image it serves (see Photos). `GET /healthz` (liveness) and `GET /readyz` (database reachable) sit outside the prefix. Every other path serves the web UI.

| Method and path | Who | Purpose |
| --- | --- | --- |
| `GET /status` | anyone | Version, database and UI state, `mail` transport, `mailConfigured`, `publicUrl`, `passkeysAvailable`, `setupRequired`, `setupTokenRequired`, active `dataKeyVersion`, `licensed` (a licence is in force: licensed or in grace) and `features`, each licensed feature's named check answered (`{"organizations": false}`); never a tier |
| `POST /setup` | nobody yet | Create the first user (`email`, `password`, `firstName`, `lastName`, all required, plus `setupToken` where the server asks for one), who is the instance administrator; 401 without the token it asks for, 409 once any user exists. Returns a session, as a cookie with `cookie: true` |
| `POST /auth/login` | user | `email` and `password` → `token`, `expiresAt`, `user`. With `cookie: true` the token is set as an http-only cookie instead and left out of the body. For someone who has a second factor the answer is `{mfaRequired, mfaToken, methods, expiresIn}` instead, with no cookie and no session: the second step is what issues one. For someone the instance policy applies to who has no factor at all it is `{mfaEnrollmentRequired, mfaToken, methods, expiresIn}`, and the enrolment routes below are what issues one |
| `POST /auth/mfa/totp` | the `mfaToken` | `mfaToken`, `code` → the session the password step withheld. A wrong code is `mfa_code_invalid` with `attemptsLeft`; five wrong ones burn the challenge and the next request is `mfa_token_invalid` |
| `POST /auth/mfa/recovery` | the `mfaToken` | `mfaToken`, `code` → the session, plus `recoveryCodesRemaining`. A code works once |
| `POST /auth/mfa/passkey/options` | the `mfaToken` | `{mfaToken}` → `{publicKey}`, the assertion options, listing that person's credentials |
| `POST /auth/mfa/passkey` | the `mfaToken` | `mfaToken`, `credential` → the session the password step withheld |
| `POST /auth/mfa/enroll/totp` | the enrolment `mfaToken` | `{mfaToken}` → the `secret` and `otpauthUri`, as the account route gives them. Only an `mfa_enroll` token resolves here |
| `POST /auth/mfa/enroll/totp:confirm` | the enrolment `mfaToken` | `mfaToken`, `code` → the session the password step withheld, with the ten `recoveryCodes` |
| `POST /auth/mfa/enroll/passkey/options` | the enrolment `mfaToken` | `{mfaToken}` → `{publicKey}`, the creation options |
| `POST /auth/mfa/enroll/passkey` | the enrolment `mfaToken` | `mfaToken`, `credential`, `name` → the session and the ten `recoveryCodes` |
| `POST /auth/passkey/options` | anyone | Start a sign-in with no password: `{challengeId, publicKey}`, with an empty credential list and user verification required |
| `POST /auth/passkey` | the `challengeId` | `challengeId`, `credential` → a session with `authMethods: ["passkey"]`. The assertion names the person; the challenge id authenticates nothing on its own |
| `POST /auth/step-up` | user | `password`, and `code` when an authenticator is enrolled → `steppedUpUntil`. Re-proves this session for ten minutes |
| `POST /auth/step-up/passkey/options` | user | → `{publicKey}`, the assertion options for re-proving this session |
| `POST /auth/step-up/passkey` | user | `{credential}` → `steppedUpUntil`, the same ten minutes the password path gives |
| `POST /auth/identity/login` | identity | `clientId` and `clientSecret` → `accessToken`, `expiresIn`, `accessTokenMaxTTL`, `tokenType` (the fields Infisical's universal auth returns). Tokens last one hour and are not extended |
| `POST /auth/logout` | any token | Revoke the calling token, or every token of the caller with `{"everywhere": true}`; clears the session cookie when that is how the caller arrived |
| `GET /auth/me` | any token | Principal type, id, name, and `canCreateProjects`, `canCreateIdentities` and `canCreateOrganizations`, already resolved; `organization`, the organization that owns the caller (null for an instance-level one), and `organizations`, every organization they hold a membership of, directly or through a group, each `{id, slug, name, roles, viaGroups, owner, canCreateProjects, canCreateIdentities}`; for users also email, names, `instanceRole` (null for a person an organization owns), `locale` and `photoUrl`; client id for identities, which carry no `instanceRole` (an identity's three `canCreate…` are always false). `canCreateProjects` is what `POST /projects` naming no organization would answer: the instance's `project: create`, or for a person an organization owns that organization's; `canCreateIdentities` is the instance's `identity: create` or any organization's; `canCreateOrganizations` is the instance's `organization: create` while the licence lets organizations grow. A user's `name` is their `displayName` when one is set, else `firstName` and `lastName` joined, and every client shows a person by that rule |
| `PUT /auth/password` | user, stepped up | `currentPassword`, `newPassword`; revokes the user's other sessions and any outstanding reset link, records `account.password_changed` and tells the address. A wrong current password counts as a failed login for the same limit |
| `POST /auth/cli` | anyone | Start a browser login for the CLI: `{label}` → `id`, `secret`, `userCode`, `expiresAt`, `pollInterval`. At most 100 pending at once |
| `GET /auth/cli/{id}` | user | Describe a pending login for the approval page: the self-reported `label`, when it started, the address it `startedFrom` and the address this request was `viewedFrom` |
| `POST /auth/cli/{id}/approve` | user | `{userCode}`, the code the CLI printed → 204. Issues a session for the CLI, stored sealed for polling and never returned to the browser; its 30-day cap is counted from the approver's own login |
| `POST /auth/cli/{id}/deny` | user | Refuse the request, from the approval page, which has the id from the link the CLI printed |
| `POST /auth/cli/{id}/poll` | anyone | `{secret}` → `status` (pending, approved, denied, expired); an approved login hands over its token once and is deleted |
| `GET /users` | instance admin | Everyone, with status, instance role (null for a person an organization owns), `organization` (the owner, null for an instance-level person) and last login. `?status=`, `?role=`, `?search=` and `?organization=` (an organization's id or slug, or `none` for the instance-level people) narrow it |
| `POST /users` | instance admin | Invite: `email`, optional `instanceRole` (`member` by default), `projects` (memberships to give them, each `{project, roles}`, checked against the inviter's own `member: grant-privileges` there) and `sendMail` (true by default) → the person, a single-use `link`, its `linkExpiresAt` and `mailSent`. The link is returned whether or not a message went out. `groups` (group ids to put them in at once). Everything the memberships would be refused for is refused before the account is made, so a refusal leaves nothing behind |
| `GET /users/{id}` | instance admin | One person |
| `PATCH /users/{id}` | instance admin | Any of `instanceRole`, `status` (`active` or `disabled`), `firstName`, `lastName`, `email`. Changing the address is how an install with no mail moves someone to a new one. An `instanceRole` for a person an organization owns is 400 `principal_out_of_scope`; disabling the last administrator of the instance or of an organization is 409 `last_admin` |
| `DELETE /users/{id}` | instance admin | `?confirm=` the address. Anonymises the row rather than removing it, because history points at it, and lets go of the organization that owned it; refused for your own account and for the last administrator of the instance or of an organization |
| `POST /users/{id}:resend-invite` | instance admin | A fresh invitation link, which voids the one it replaces. Only for someone who has not accepted |
| `POST /users/{id}:reset-password` | instance admin | Revoke the person's sessions and issue a one-hour reset link. An administrator never types a password for someone else |
| `POST /users/{id}:reset-mfa` | instance admin | Remove every second factor and the recovery codes, revoke every session and half-finished sign-in, record `user.mfa_reset` and mail a notice. Refused for your own account. The password is untouched |
| `GET /directory/users` | `member: create` in some project — one live project whose whole rule list for the caller, an organization's guardrails included, allows it — or instance admin | `?query=`: a name prefix or an exact address, at most ten matches, so someone can be found without the whole list. Scoped in the query: an instance admin finds anybody; a person an organization owns finds its people and its external members; anybody else finds the instance-level people and the people of the organizations they hold a membership of |
| `GET /account` | user | The caller's own record: the user (with `canCreateProjects`, `canCreateIdentities` and `organization`), `organization` and `organizations` as `/auth/me` has them, their `locale`, the `pendingEmail` waiting to be confirmed, when the password was last changed, and the groups they are in and projects they can reach, each project with its `color`, the roles they hold and the groups those come through |
| `PATCH /account` | user | Any of `firstName`, `lastName`, `displayName`, `locale`. An empty `displayName` clears it and the two names are shown again; an empty `locale` clears it and the browser decides |
| `POST /account/email` | user, stepped up | `newEmail`, `currentPassword` → 202 with the `pendingEmail`. A confirmation link goes to the new address and a notice with no link to the old one; nothing changes until the link is followed. 409 `mail_not_configured` where there is no relay, since nothing could prove the address — an administrator changes it with `PATCH /users/{id}` instead |
| `POST /account/email:confirm` | the link | `{"token": "hke_…"}` → 204. The address becomes the login name and every session of that person is revoked. A link that will not resolve is `email_change_invalid`, whatever the reason |
| `DELETE /account/email` | user | Withdraw an outstanding change, which voids the link. 204 whether or not there was one |
| `GET /account/sessions` | user | Every live session of the caller, with how it came about (`browser`, `cli`), its label, user agent, address and times, and which one is `current`. Never a token or a hash. A CLI login request nobody has approved yet belongs to nobody and is listed to nobody; it is approved or denied from the page its link opens |
| `DELETE /account/sessions/{id}` | user | Sign one session out, the calling one included. Anything that is not a live session of the caller's own is `session_not_found` |
| `POST /account/sessions:revoke-others` | user | Sign out everywhere else → `{"revoked": 2}`. The calling session is always kept |
| `GET /account/mfa` | user | What is set up: `enabled`, `totp` (`confirmedAt`, `lastUsedAt`) or null, `passkeys`, `recoveryCodesRemaining`, `requiredByPolicy` and `passkeysAvailable` |
| `POST /account/mfa/totp` | user, stepped up | Begin: the base32 `secret` and the `otpauthUri`, returned once. The browser draws the QR code itself |
| `POST /account/mfa/totp:confirm` | user, stepped up | `{code}` turns it on. When it is the first factor the answer carries the ten `recoveryCodes`, shown once; otherwise they are null |
| `DELETE /account/mfa/totp` | user, stepped up | Remove it, which turns two-step verification off and takes the recovery codes with it. 204 whether or not there was one |
| `POST /account/mfa/recovery-codes:regenerate` | user, stepped up | Replace all ten and return them once |
| `GET /account/passkeys` | user | The caller's own credentials: `id`, `name`, `synced`, `createdAt`, `lastUsedAt`. Never the credential itself |
| `POST /account/passkeys/options` | user, stepped up | Begin registration → `{publicKey}`: attestation `none`, a discoverable credential, user verification required, and the credentials already registered in `excludeCredentials` |
| `POST /account/passkeys` | user, stepped up | `credential`, `name` → the `passkey`, plus the ten `recoveryCodes` when it is the first factor of any kind and null otherwise |
| `PATCH /account/passkeys/{id}` | user | `{name}`. Renaming is cosmetic, so it needs no step-up |
| `DELETE /account/passkeys/{id}` | user, stepped up | Remove one. Removing the last factor turns two-step verification off and takes the recovery codes with it |
| `PUT /account/photo` | user | Your profile photo: the image itself as the body, `image/jpeg`, `image/png` or `image/webp`, at most 5 MiB. The one route that does not take JSON → `photoUrl` |
| `DELETE /account/photo` | user | Remove your own photo |
| `GET /users/{id}/photo` | any token | The stored 256 by 256 JPEG, or 404 `photo_not_found`. The one cacheable API response |
| `DELETE /users/{id}/photo` | instance admin | Remove someone else's photo |
| `GET /instance/settings` | instance admin | The instance's own `id`, `requireMfa` (`off`, `admins`, `everyone`), `hiddenBuiltInRoles`, and two read-only counts: `usersWithoutMfa`, scoped by `?for=off\|admins\|everyone` to the people that level would apply to, and `hiddenRoleAssignments`, how many memberships hold each built-in slug now |
| `PATCH /instance/settings` | instance admin | Any of `requireMfa` and `hiddenBuiltInRoles` (the whole set, drawn from `member`, `viewer` and `no-access`; `admin` is `role_cannot_be_hidden` and anything else unknown `setting_invalid`) |
| `GET /instance/license` | instance admin | The licence (see Licence): `state` (`community`, `licensed`, `grace`, `lapsed`), `licensed`, `features`, `keyFromEnvironment`, and from the lease in force `licenseId`, `subscriptionEndsAt`, `leaseIssuedAt`, `leaseValidUntil`, with `revokedAt`, `graceEndsAt` and `lastCheckIn` (`at`, `outcome`, and the `counts` it sent). Never the key |
| `PUT /instance/license` | instance admin | `key`: checks it in at once and keeps it only if a lease comes back that verifies → the licence. 400 `license_invalid`, 409 `license_bound_elsewhere`, 502 `license_service_unreachable`; 409 `license_read_only` while `HEARTHKEY_LICENSE_KEY` is set |
| `DELETE /instance/license` | instance admin | Forget the stored key, the lease and the last check-in. 409 `license_read_only` while `HEARTHKEY_LICENSE_KEY` is set |
| `POST /instance/license:check-in` | instance admin | Check the held key in now → the licence; a failure answers its code as `PUT` does and is recorded as the last check-in. With no key nothing is contacted |
| `GET /instance/privileges` | instance admin | Who was given an instance permission without being made an administrator. `?type=user\|group` and `?subjectId=` narrow it, and an expired grant is listed with `expired: true` until someone removes it |
| `POST /instance/privileges` | instance admin | Grant one: `subject` (`{"type": "user" \| "group", "id": "…"}`), `permissions` (one rule: `[{"subject": "project", "action": ["create"]}]`, `identity` or `organization` in place of `project`) and an optional `temporaryRange` such as `7d` |
| `DELETE /instance/privileges/{id}` | instance admin | Revoke one. The holder loses it on their next request; nothing is cached |
| `GET /groups` | instance `groups: read` | Every group in slug order, each with its instance role, `canCreateProjects`, `source`, `memberCount` and `organization` (the owner, null for an instance-level group). `?search=` keeps the ones whose `name` or `slug` contains it and `?organization=` (id, slug or `none`) the ones one owner has |
| `POST /groups` | instance `groups: create` | `name`, optional `slug` (suggested from the name), `description` and `instanceRole` (`admin` or `member`; none by default). 409 `group_slug_taken` |
| `GET /groups/{id}` | instance `groups: read` | One group with `projects`: every live project it is attached to and the roles its membership carries there (`inherited` false, `organization` null), then every live project of a live organization whose membership of the group carries project roles, with those roles, `inherited` true and `organization` naming it; each part by slug, so a project reached both ways is listed twice |
| `PATCH /groups/{id}` | instance `groups: edit` | Any of `name`, `slug`, `description`, `instanceRole`; an empty or null `instanceRole` takes the role away, and one for a group an organization owns is 400 `principal_out_of_scope` |
| `DELETE /groups/{id}` | instance `groups: delete` | Delete the group. Its members, its project memberships and its instance privileges go with it, so everybody in it loses what it reached on their next request |
| `GET · POST /groups/{id}/members` | instance `groups: read · edit` | Who is in it, oldest first; `?search=` keeps the members whose name contains it (a person's display, first or last name or email, an identity's name). Add a user or an identity with `{"subject": {"type", "id"}}`. A group is never a member of a group: groups do not nest. An instance-level group holds only instance-level principals and an organization's group only its own and its external members (400 `principal_out_of_scope`, 409 `external_members_not_allowed`) |
| `DELETE /groups/{id}/members/{memberId}` | instance `groups: edit` | Take one principal out. They lose what the group reached on their next request |
| `GET /invitations/{token}` | the link | Who invited whom, until when, and the `organization` the account will belong to (null for an instance-level one) |
| `POST /invitations/{token}:accept` | the link | `firstName`, `lastName`, `password` → a session, as a cookie with `cookie: true` |
| `POST /auth/password/forgot` | anyone | `{email}` → always 202 with an empty body. A link goes out only to an active account on an install with mail configured |
| `POST /auth/password/reset` | the link | `token`, `newPassword` → 204. Every session is revoked and the address is told. A user holds one reset link at a time: issuing one (here, `:reset-password` or `-reset-link`) voids the one before, and changing or resetting the password deletes it |
| `GET /projects` | any token | The caller's projects, each with its environments inline, with the roles they hold there. An instance administrator may ask for `?all=true`, which is every project including the deleted ones, each with `isMember` and `admins` (who holds `admin` there, directly and live); for anybody else `?all=true` is still their own, and `admins` is left out. `?search=` keeps the projects whose `name` or `slug` contains it, with or without `?all=true`. Every project response names its `organization` (`{id, slug, name}`, null for an instance-level project) and `mfaRequiredBy`, the level whose two-step requirement applies to the caller acting there (`organization`, `instance` or null), with `mfaRequired` true only when the organization's door refuses the caller's session for want of a second step |
| `POST /projects` | user with `project: create` at the instance, or in the organization named | `name`, optional `slug` (suggested from the name), `description`, `color` (one of `red`, `orange`, `amber`, `lime`, `green`, `teal`, `sky`, `blue`, `violet`, `pink`; chosen at random when absent, `setting_invalid` when unknown), and the environments to start with: `environments` (a list of `name` and `slug`), `environmentsFrom` (another project's id or slug), or neither, which is `dev`, `staging`, `prod`. `organizationId` creates it in an organization, which needs that organization's `project: create` and a licence that lets organizations grow (403 `license_required`); an organization the caller may not see is 404 `organization_not_found`. A person an organization owns creates projects there alone: no `organizationId` means theirs, and anything else is 400 `principal_out_of_scope` |
| `GET /projects/{project}` | member | One project by id or slug, with its environments and the caller's roles in it |
| `PATCH /projects/{project}` | `project: edit` | `name`, `slug`, `description`, `organizationId` (see Organizations), `secretOverwrite` (`error`, `warn` or `overwrite`: what a write with `add` does when the key is already there; `warn` by default) and/or `defaultEnvironments` (the slugs a new secret is offered in, the whole set, `[]` for none) and/or `color`. An unknown value or slug is `setting_invalid`. Every project response carries `color`, `secretOverwrite` and `defaultEnvironments` |
| `DELETE /projects/{project}` | `project: delete` | Soft delete with `?confirm=` the slug. Every route answers `project_not_found` at once and the slug is free again; nothing is destroyed |
| `POST /projects/{project}:join` | instance admin | Give yourself an `admin` membership of a project you can see. Audited as `project.joined_by_admin`, and its other administrators see the membership like any other |
| `POST /projects/{project}:leave` | member | Give up your own membership. The last administrator may not |
| `POST /projects/{project}:restore` | instance admin | Bring a deleted project back, optionally `{"slug": "new-slug"}` when the old one has been taken |
| `POST /projects/{project}:purge` | instance admin | Destroy a deleted project and everything in it, with `?confirm=` the slug. The one operation that deletes ciphertext |
| `GET /projects/{project}/permissions` | member | The caller's own resolved rules and role slugs, for a client to decide what to offer |
| `GET · POST …/memberships` | `member`, `identity` or `groups: read`· plus `create` and `grant-privileges` | Who may reach the project, oldest first. `?type=user\|identity\|group` narrows the listing, `?search=` keeps the members whose name contains it (a person's display, first or last name or email, an identity's name, a group's name or slug), and `?role=` the ones holding that role slug, built-in or custom, on the membership itself or, for a person or an identity, through a group of theirs that is a member (as `viaGroups` shows it); a slug nobody holds is an empty page, not an error. After the project's own memberships come, as one paged sequence, the memberships of its organization that carry project roles or project privileges, marked `inherited` with `scope` `organization` and the `organization`, their `roles` being the project roles they apply here and `privilegeCount` their project privileges; `?type=`, `?search=` and `?role=` apply to them too, and a group reaching the project through the organization is named in `viaGroups` with its `organization`. Every row says whether its principal is `external`. A body names the principal and the roles to give it (`projectRoles` is 400 `field_not_supported` here) |
| `GET …/memberships/{id}` | `read` on the principal's subject | One membership, its own or an inherited one |
| `PATCH · DELETE …/memberships/{id}` | `grant-privileges` · `delete` on the principal's subject | Replace the roles a membership carries, or take it away. 409 `last_admin` when it is the last one; an inherited membership is changed at its organization (409 `membership_inherited` here, for every write below it too) |
| `GET · POST …/memberships/{id}/privileges` | `read` · `grant-privileges` on the principal's subject | The additional privileges on one membership: a rule list attached to the membership rather than to a role, each optionally temporary. Expired ones are listed with `expired: true` |
| `PATCH · DELETE …/privileges/{slug}` | `grant-privileges` on the principal's subject | Change or revoke one. An unchanged `temporaryRange` keeps the window it is already running; an empty one makes the grant permanent |
| `GET · POST …/roles` | `role: read · create` | The project's roles: the four built-in ones first, in their fixed order and marked `builtIn`, with their rules and whether each is hidden and at which level, then the ones it wrote itself by slug, then its organization's custom roles by slug, marked by `organization` and read-only here (a write is 404 `role_not_found`); every one says `scope` `project`. They are one paged sequence, so a page can hold both and a cursor can point into either part; `?search=` keeps the roles whose `name` or `slug` contains it. A body is `slug`, `name`, `description` and `permissions` |
| `GET · PATCH · DELETE …/roles/{slug}` | `role: read · edit · delete` | One role. A custom role takes any of `slug`, `name`, `description`, `permissions`; a built-in slug takes only `{"hidden": bool}` and cannot be deleted. 409 `role_in_use` with the count |
| `POST …/permissions:check` | `member: read` | For a named principal, an action and an address: `allowed`, a `reason` (`allowed`, `forbidden`, `no_rule`) and every rule that matched with the role or privilege it came from, how it is held (`direct`, `group:<slug>`, `organization:<slug>`, `organization:<slug> group:<slug>`) and where it sits in that document |
| `GET /projects/{project}/environments` | `environments: read` | The environments in position order |
| `POST …/environments` | `environments: create` | `name`, optional `slug` and `position` (appended by default) |
| `PATCH …/environments/{env}` | `environments: edit` | `name`, `slug` and/or `position`; repositioning renumbers the rest in one transaction. Re-slugging one that roles or privileges name is 409 `environment_slug_in_use` with the counts, unless the body carries `rewriteRules: true`, which rewrites them in the same transaction. In an organization's project its custom roles, its memberships' project privileges and its guardrails are counted too and never rewritten from a project: while one of them names the slug the rename is refused, `rewriteRules` or not |
| `DELETE …/environments/{env}` | `environments: delete` | Soft delete with `?confirm=` the slug; reads of it answer `environment_not_found` at once |
| `GET …/folders` | `secret-folders: read` | The project's folders inside `?path=` (the root by default), or the whole subtree with `?recursive=true`, each with what it holds: its live subfolders, and the secrets directly in it the caller may describe, across every environment. A folder the caller's rules do not reach is not listed. `?search=` keeps the ones whose `name` contains it, case-insensitively |
| `POST …/folders` | `secret-folders: create` on each level created | `path`, `name`, optional `description`; the levels above it are created too. 409 `folder_exists` |
| `PATCH …/folders/{id}` | `secret-folders: edit`, plus `delete` across the subtree and `create` where it is going, for the secrets of every environment | Any of `description`, `name` (the new last segment) and `parentPath` (the folder it moves into). A rename or a move rewrites the subtree's paths and touches no value; 409 `folder_exists`, `folder_move_into_self`, `folder_is_root` |
| `DELETE …/folders/{id}` | `secret-folders: delete`, and `secrets: delete` across the subtree in every environment | Soft delete; 409 `folder_not_empty` unless `?recursive=true`, which takes the subtree and its secrets, in every environment, in one transaction |
| `GET …/environments/{env}/secrets` | `secrets: describeSecret` | Keys with their folder, comment, version, who last wrote them and timestamps, no values. `?path=` and `?recursive=true` select the folder, `?search=` keeps the ones whose `key` contains it, case-insensitively. A key the caller may not describe is absent; one whose value they may not read carries `secretValueHidden` |
| `GET /projects/{project}/secrets:overview` | member; `secrets: describeSecret` per environment | For `?path=`, across every environment of the project at once: which environments the caller may describe anything there (`access`), the child folders the caller may read with their secret counts by environment, and the keys with whether each lives there, by environment. An environment with no access reports `access: false` and every cell of its column `null`; one the caller may describe in reports `false` or `0` for something merely not there. No value is read. It pages like a list over one sequence of rows, the folders by name and then the keys by key, and a page may hold both: `folders` and `keys` are this page's, `folderCount` and `keyCount` count each kind across every page and `totalCount` is their sum. A folder row carries its `id` and `description`. `?search=` keeps the folders whose name and the keys that contain it; `?env=` (repeatable) keeps the keys that one of those environments the caller may describe in holds, leaves the folders and every row's cells alone, and ignores a slug the project lacks |
| `GET …/environments/{env}/secrets/{path}/{key}` | `secrets: readValue` | One secret with its value. `?version=N` reads history. With `describeSecret` and not `readValue` the answer carries `secretValueHidden: true` and no `value`; without `describeSecret` it is `secret_not_found` |
| `GET …/secrets/{path}/{key}/versions` | `secrets: describeSecret` | Who wrote each version and when, no values |
| `PUT …/environments/{env}/secrets/{path}/{key}` | `secrets: create` or `edit` | `value`, optional `comment`, `createFolders` (false by default). 201 on create, 200 on update. Writing the current value again is a no-op. A missing folder answers `folder_not_found` naming the first level that is not there, unless `createFolders` is set, and the response then lists what it created in `createdFolders`. A key that fires a check at warn level (see Key policy) is refused with `key_acknowledgement_required` and the `warnings` in its params until the write is repeated with `acknowledgeWarnings: true`; the response then carries the same `warnings`. `add: true` says the write means to add the key: if it is already there and the caller may describe it, the project's `secretOverwrite` answers with 409 `secret_exists` (`error`), a `secret_exists` finding among the `warnings` to acknowledge (`warn`), or an ordinary update (`overwrite`); without `add` a write is an upsert |
| `DELETE …/environments/{env}/secrets/{path}/{key}` | `secrets: delete` | Soft delete; the key can be created again |
| `POST …/environments/{env}/secrets:move` | `secrets: delete` at the source and `create` at the destination | `{"from": "/jellyfin", "to": "/media", "keys": [...]}` → `{"moved": 1}`. Only this environment's copies of the keys move. Both folders must exist, a key already at the destination is 409 `secret_exists` and one that is not at the source 404 `secret_not_found`, and either way nothing moves. No value is opened or sealed again |
| `POST …/environments/{env}/secrets:export` | `secrets: readValue` | `{"paths": [...], "recursive": false}` (no paths means everything readable in that environment; at most 32) → current values in one round trip. A key the caller may describe and not read is left out. It pages on the query string, like every other listing |
| `GET /identities` | user | The identities the caller manages — the ones they made, the ones owned by organizations where they hold `identity: read` (through the organization's door), or every one for an instance admin — in name order, with their client ids, last logins, `createdBy` (the person who made it, null when nobody is recorded) and `organization` (the owner, null for an instance-level identity); `?search=` keeps the ones whose `name` contains it and `?organization=` (id, slug or `none`) the ones one owner has. An identity's record carries no access: what it may do is its project memberships |
| `POST /identities` | user with `identity: create` at the instance, or in the organization named | `name` → the identity plus `clientSecret`, the only time it is returned. The caller is recorded as `createdBy` and manages it from then on. `organizationId` makes one the organization owns, which needs its `identity: create` and a licence that lets organizations grow; a person an organization owns makes theirs there, and naming anything else is 400 `principal_out_of_scope` |
| `GET /identities/{id}` | user who manages it | One identity; one the caller does not manage is 404 `identity_not_found`, like one that does not exist |
| `PATCH /identities/{id}` | user who manages it | `name`. Give an identity access by adding it to a project's memberships; tokens already issued see the new membership on their next request, because nothing is cached |
| `POST /identities/{id}/rotate` | user who manages it | New `clientSecret`; the old one stops working, existing tokens live out their hour |
| `DELETE /identities/{id}` | user who manages it | Delete the identity and revoke its tokens |

A secret lives in an environment of a project, in a folder of that project, and nothing in one project or environment is reachable from another: the pair in the path becomes a predicate on every query. The folder tree belongs to the project and every environment shares it, so its routes take only `{project}`; a folder holds each environment's own secrets. `{project}` is a project id or its slug, and `{env}` is an environment slug; a slug is 1 to 64 lowercase letters, digits and hyphens, never starting or ending with a hyphen and never parseable as a UUID, so a path segment is unambiguously an id or a slug.

Every project has a root folder, `/`, from the moment it is created, and folders below it are rows with their absolute path on them. A secret's address is the folder path and the key, joined in a URL and in the CLI: `/jellyfin/db/PASSWORD` is the key `PASSWORD` in the folder `/jellyfin/db`. The last segment is always the key, so a key cannot contain `/`; a path is at most 1,024 characters and 32 levels deep. The wildcard route takes the address with its slashes unescaped, and the literal suffix `/versions` is the history sub-resource: a secret whose key is exactly `versions` is addressed with that one slash escaped, `…/secrets/jellyfin%2Fversions`. Deleting a folder is a soft delete, so a deleted secret keeps a readable location in its history.

A new instance has no projects: nothing creates one on its behalf, and the first thing to do with a fresh server is `POST /projects`, which makes the caller its first administrator in the same transaction. Deleting a project or an environment is a soft delete that frees the slug and hides everything below it at once; only `:purge` destroys anything.

**Who a route answers is decided per project, per request.** The column above names the permission each one needs; a caller who holds no membership of the project in the path is answered 404 `project_not_found` on every one of them, so a slug cannot be probed, and every other refusal is 403 `permission_denied` naming the `subject` and the `action` in its params. A member of a project owned by an organization whose two-step requirement applies to them, and whose session never took a second step, is answered 403 `mfa_required_by_organization` instead, naming the organization, decided between those two so that a stranger still learns nothing and a member learns why. A project in no organization asks nothing more than its memberships. An instance administrator is not implicitly a member: they can see that a project exists and must `:join` it, which is recorded, before they can read anything in it. Machine identities hold memberships like people, so a route is user-only only where the thing it does belongs to a person (creating a project, joining, leaving, the account and the administration of the instance).

List routes page: `?limit=` (default 100, at most 1,000) and `?cursor=`, an opaque string from the previous response's `nextCursor`, which is `null` on the last page, and every one answers `totalCount`, how many rows the listing holds across every page with the same filters and the same narrowing by what the caller may read, whatever `limit` and `cursor` say. Every one also answers where the page sits: `offset`, how many of those rows come before its first row (0 on the first page), so a page shows rows `offset + 1` to `offset + rows` of `totalCount`, and `prevCursor`, `null` on the first page and otherwise a cursor that, sent back as `cursor` with the same filters and `limit`, answers the page that ends just before this one: the `limit` rows before it, or the first page when fewer come before it. A page opened from a remembered cursor therefore knows its place and its way back without the cursors of the pages before it. Both come from the same query as the rows and the count, the two-part sequences (built-in then custom roles; folder then key rows on `secrets:overview`) included, and a cursor past the last row is an empty page whose `offset` is `totalCount` and whose `prevCursor` leads to the last rows. The previous page's cursor, when that page is the first, is the fixed string `start`, which reads as no cursor at all; a client never needs to tell it from another, and may drop the cursor from an address whose answer's `offset` is 0. A cursor is only good for the filters it was issued under: a client that changes one starts again without it. A bad `limit` is 400 `limit_invalid` and a cursor that will not decode 400 `cursor_invalid`; one that decodes but was made up resumes somewhere in the listing, because a cursor grants nothing. `?search=`, wherever a route takes it, is a case-insensitive substring match and an empty one narrows nothing. `GET …/environments` is not paged. Every write logs one line naming the actor, the project, the environment, the folder and the key.

### Key policy

A key is at most 256 characters of UTF-8 without NUL, and never contains `*`, the wildcard a rule's globs are written with, or `/`, which separates it from its folder; those rules are in the database constraint and nothing turns them off. A folder name is one segment and follows exactly the same rules. Everything else about a key's shape is a set of checks, each looking for one kind of trouble a key can cause once it becomes an environment variable name, a line in a dotenv file or a column on a terminal. Each check has a level: `error` refuses the write with the code in the table below; `warn` refuses it once, answering `key_acknowledgement_required` with the findings as `warnings` in its params, and accepts it when the client repeats the write with `acknowledgeWarnings: true`, reporting the same `warnings` in the response and in the server log (`msg="secret key check"`); and `off` ignores it. The web UI shows the findings in the sheet and turns Save into Save anyway; the CLI needs `--acknowledge-warnings`. Set `HEARTHKEY_KEY_CHECK_<CHECK>` to change one; everything but `uppercase` defaults to `error`, so out of the box a key or a folder name is letters, digits, `_`, `.` and `-`, exactly the grammar an environment variable and a shell are happy with. The checks apply to a folder name as they do to a key, with two differences: `uppercase` is about key names and is never applied to a folder, and a warn-level finding on a folder name is accepted silently, because a folder is named on the way to a write and there is nothing to acknowledge it with. A folder is checked against the policy only when the write would create it, so a folder named under a looser policy stays writable afterwards. Reads and deletes apply only the fixed rules, so a key written under a looser policy stays reachable after the policy is tightened.

| Check | Refuses | Why |
| --- | --- | --- |
| `HEARTHKEY_KEY_CHECK_CONTROL` | control characters (below 0x20 except tab, 0x7f, U+0080 to U+009F) | terminal escape sequences and broken log lines |
| `HEARTHKEY_KEY_CHECK_SHELL` | `= ; & \| < > ( ) { } [ ] $ \` \ ! # ~ ? ^` | shell and dotenv syntax; `X=1; curl … #` as a key is a command once the export is eval'd |
| `HEARTHKEY_KEY_CHECK_QUOTES` | `'` and `"` | quoting in every file format |
| `HEARTHKEY_KEY_CHECK_WHITESPACE` | space and tab | word splitting |
| `HEARTHKEY_KEY_CHECK_PUNCTUATION` | `@ + , %` | not valid in a variable name, but harmless in a file |
| `HEARTHKEY_KEY_CHECK_COLON` | `:` | yaml `key: value` lines; Infisical secret names refuse it too |
| `HEARTHKEY_KEY_CHECK_NON_ASCII` | anything outside ASCII | variable names, homoglyphs, bidi controls |
| `HEARTHKEY_KEY_CHECK_STRUCTURE` | a key or folder name that is empty or starts with `.` or `-` | a name that hides, and, for a leading `-`, a key that looks like a flag |
| `HEARTHKEY_KEY_CHECK_UPPERCASE` | a lowercase key (default `off`) | the convention Infisical's uppercase project setting enforces; folder names such as `jellyfin` are exempt and stay lowercase |

The CLI adds its own two lists when it turns keys into variables: names that change how a program loads code (`PATH`, `LD_*`, `DYLD_*`, `BASH_ENV`, `PYTHONPATH`, `NODE_OPTIONS` and the like) are an error, and names that belong to the session (`HOME`, `USER`, `TERM`, `SHELL`, `XDG_*`, `LC_*`) are dropped with a warning. Those are about the process being started, not the key, so they live there.
The CLI logs in through the browser the way a device flow does: it starts a login, prints a link to `/cli-login?id=…` in the web UI and an eight-letter user code, and polls. The page shows what the server knows about the request (when it started, the address it came from, the address the approver is on) and the terminal's self-reported name, and asks for the code; only a matching code approves, so a link alone, sent by someone else, cannot be. The session is issued for the CLI, sealed on the server for its poll, and never returned to the browser; its 30-day cap is counted from the approver's login, so approving cannot renew a session past that. Requests expire after ten minutes; an approved but unclaimed session is revoked when its request is swept.

### People

An instance has as many people as it is given. The first is created by setup and is the instance administrator; everyone else is invited. An invitation creates the user row straight away, as `invited`, so access can be given to it before the person has ever signed in, and issues a single-use link that lasts 72 hours. The groups and the project memberships it asks for are resolved and validated first — by the same code that would write them, so a role that is hidden (`role_hidden`), a slug that is no role (`role_not_found`) and the same project named twice (`membership_exists`) are all answered before anything exists — because the administrator who is told no must not also be left with an account, a link they never saw and a message already gone. Accepting it asks for a first name, a last name and a password under the usual policy, sets the account `active` and answers with a session, so nobody is sent to the login page to type what they just chose. The address was fixed by the invitation, so it is verified by the fact that the link arrived.

**Claiming a fresh instance.** Setup is open to whoever reaches the server first, which is fine on a private network and is not once the hostname resolves and the certificate is issued before anybody opens the page. `HEARTHKEY_REQUIRE_SETUP_TOKEN=true` closes that window: `POST /setup` then also asks for a token, and nothing else about the first run changes. The token is derived from the root key rather than generated and stored — `HMAC-SHA256(root key, "hk:setup:v1")`, printed as `hks_…` — so there is no row, every replica of one deployment agrees on it, and whoever provisioned the root key can compute it without reading a log. The server logs it at start-up while the instance is unclaimed, and `hearthkey-server -setup-token` prints it again from the key alone, with no database and no listener. `GET /status` reports `setupTokenRequired`, so a client asks for the token instead of collecting a password the server will refuse; a missing or wrong one is 401 `setup_token_invalid`, compared in constant time and counted by the same per-address budget and per-credential backoff a password goes through. It opens nothing after setup: the route is closed for good once a user exists, whatever is presented.

Those links live in `user_action_tokens`, never in `access_tokens`, and carry a prefix that says what they are: `hki_` invitation, `hkr_` password reset, `hke_` email change. Thirty-two random bytes of which only the SHA-256 is stored, usable once, and issuing a new one for the same person and purpose voids the one it replaces. The table is separate on purpose: `access_tokens` is what the bearer middleware resolves, and a link that arrives by email must never be able to pass as a session, whatever that middleware is later written to do. Every reason a link will not resolve — used, superseded, expired, never valid — answers one code (`invitation_invalid`, `reset_token_invalid`), which never says which and never confirms that an account exists.

There are two ways off an instance. **Disabling** is the normal one: every token and every CLI login the person approved goes in the same transaction, login answers `account_disabled` but only after the right password, and memberships, group membership and history stay exactly as they were, so enabling puts the person back. **Deleting** is for removing someone's data: the row stays, because secret versions and audit lines point at it, and everything identifying goes — the address becomes an unroutable placeholder, the names and the hash are cleared, memberships and links are removed. It asks for the address as confirmation and is refused for your own account and for the last active administrator, as is demoting or disabling that administrator (`last_admin`, `cannot_modify_self`).

An administrator never types a password for someone else: `:reset-password` revokes the person's sessions and issues a one-hour link, shown once and mailed. `POST /auth/password/forgot` is the self-service path and always answers 202 after the same work, whoever was asked about, through the same per-address budget failed logins use; a message goes out only to an active account on an install with mail configured, on its own goroutine so the answer never waits on a relay. With no relay there is no way to prove an address, so the login page says to ask an administrator, and the administrator has the link in front of them. If nobody can sign in at all, `hearthkey-server -reset-link` is the way back (see Backup and restore).

The instance role is a membership with no project, held by a person or by a group: `admin` or `member`, one row in `memberships` and one in `membership_roles`. A role a group carries applies to the people in it, so "everyone in *ops* administers the instance" is one assignment; the role somebody holds in their own right is what a `PATCH` writes and what the `last_admin` guard counts, because a role handed out by a group can be taken away by changing the group. `admin` holds every instance permission — people, identities, groups, settings, and creating projects; `member` holds nothing by itself, and everything a member can do comes from project memberships and from the instance privileges below. The same tables carry project memberships when those arrive; a role assignment can be temporary, and every query that reads one filters on the window rather than waiting for a job to remove it.

An **instance privilege** gives one person or one group an instance permission without making them an administrator, and is how creating projects and creating machine identities are handed out: a grant is one rule naming one of `project: create`, `identity: create` and `organization: create` (`[{"subject": "identity", "action": ["create"]}]`), and anything else is refused with `permissions_invalid` naming the rule and the reason, so the table does not change when more permissions become grantable. A grant may carry a `temporaryRange` (`4h`, `7d`), from which the server derives the window; the request never sends the window itself. Expiry is a filter in the query that reads the row rather than a job, so a grant stops working the moment it runs out, and the row stays listed, marked `expired`, until someone removes it — "who could do this last Tuesday" is a question the listing answers. Granting to an administrator is allowed and changes nothing until they stop being one; disabling someone leaves their grants alone, because enabling puts them back as they were, and deleting (anonymising) them takes the grants with the memberships. A grant a group holds reaches its user members and never its identities, because creating a project or an identity is a user-session route. `canCreateProjects` on `GET /auth/me`, on a user and on a group, and `canCreateIdentities` on `GET /auth/me` and on a user, are the resolved answers — the role or a grant in force, their own or a group's — so no client evaluates the document, and nothing is cached, so a grant, a revocation and joining or leaving a group all take effect on the next request.

A **group** is a named set of users and identities that joins a project as one, so that access follows team membership: add somebody to *platform* and they have what the platform team has everywhere it reaches, with one audit event each way rather than one per project. Groups hold machine identities as well as people, because resolving a membership already handles both, and groups do not nest — there is no column in `group_members` for one, so it is the schema that says so rather than a rule somebody has to remember. A group joins a project exactly as a person does, a membership with one or more roles, and a caller's rules are the union of what they hold directly and what every group of theirs holds, with forbid winning across the lot; `viaGroups` on a project, a membership and the account page says where the access came from. Making groups and deciding who is in them is an instance permission, while attaching one to a project is that project's `groups: create` plus `grant-privileges`, so a project administrator can use a group and cannot add themselves to one that reaches somewhere else. A group's administrator membership keeps a project administered only while somebody who can sign in is in it: an empty group, or one of machine identities, is nobody to leave a project to. `source` is `local` for every group today; `oidc`, `scim` and `ldap` are reserved so that a directory-synced group can be recognised and refused every write (`group_read_only`) when SSO arrives.

Machine identities log in with a client id (a UUID) and a client secret, shown once at creation and on rotation and stored as an Argon2id hash like a password. An identity holds memberships of projects the way a person does, and they are the whole of what it may do: a role or a privilege there can let it read, and can let it write. Making one is the instance permission `identity: create`, which administrators hold and anyone else can be granted as an instance privilege; the person who made an identity manages it — renames it, rotates its secret, deletes it — and so does every instance administrator, who alone manages the ones made before makers were recorded. Which identities a caller manages is a filter in the query, so one they do not manage answers `identity_not_found`. The rules resolved from those memberships are a predicate on every query, so a secret an identity may not describe looks like one that is not there.

Authenticated requests send `Authorization: Bearer <token>`, or, for the web UI, carry the same token in the session cookie. The cookie is http-only and `SameSite=Strict`; behind TLS it is `__Host-hearthkey_session`, which pins it to the host, and over plain HTTP it is `hearthkey_session` without `Secure`, with a warning in the log. A state-changing request authenticated by the cookie must come from this site: `Sec-Fetch-Site: same-origin`, or, when a browser sends no fetch metadata, an `Origin` matching the origin the browser used (`X-Forwarded-Host` and `X-Forwarded-Proto` from a proxy, else the request's own host and scheme); anything else is a 403. The CLI, machine identities and scripts keep using bearer tokens, and one `access_tokens` row backs both forms, so revocation, expiry on use and sign-out-everywhere are the same. Tokens are opaque 32-byte random values; only their SHA-256 is stored, so revocation is immediate and a database leak yields nothing usable. User sessions last 12 hours from last use, up to 30 days from login. Passwords are Argon2id with the parameters embedded in the hash. Failed logins are limited on two axes, and neither can lock the real operator out. Per client address, 50 failures on any credentials within 15 minutes answer 429 with `Retry-After` before the password is looked at; only that address is affected. Per email or client id, five failures within 15 minutes are free, and after that every attempt on that credential waits, one second doubling per failure up to 30 seconds, one attempt at a time, before the password is checked: a wrong password then answers 429 naming the next wait, and a right one gets in after the wait. Argon2 work is bounded process-wide as well, so a flood spread over many addresses and credentials queues briefly and then answers 429 rather than exhausting the server. An unknown email costs the same time as a wrong password, and a wrong current password on a password change counts like a failed login, so a hijacked session guesses no faster than an anonymous one. The address comes from `X-Forwarded-For` only when the connection peer is in `HEARTHKEY_TRUSTED_PROXIES` (see Reverse proxies); otherwise it is the peer itself.

### Two-step verification

A secrets manager's login is the most valuable password its users have, so a second factor is offered that works on a homelab with no mail server and no public hostname. There are two: an **authenticator app** and **passkeys**. The app is RFC 6238 with the parameters every app supports (SHA-1, six digits, thirty seconds, one step of tolerance either side, a 160-bit secret), so it works offline, over plain HTTP on a LAN, on any phone or password manager. One per user. Codes by email or SMS never will be offered, because a second factor that lives in a mailbox is as strong as that mailbox, and a reset link goes to the same place.

The shared secret is sealed under the data key with the user's id as associated data (`hk:totp:<id>`), so a database dump alone yields no working secret and a row copied onto another account will not open. The last accepted time step is stored and moved forward in the same statement that checks it, so a code cannot be replayed inside its own thirty seconds, even by two requests at once. `POST /account/mfa/totp` returns the base32 secret and the `otpauth://` URI once; the browser draws the QR code from the URI, and the server never renders a secret into an image.

**Passkeys** are the phishing-resistant factor, through `go-webauthn/webauthn`. Any number per user, each named. What an authenticator signs is the origin the browser was really on, against the relying-party id the credential was created for, which is what makes a passkey unphishable and also what makes it need a stable HTTPS origin. The relying-party id is therefore the host of `HEARTHKEY_PUBLIC_URL` and the allowed origins are that URL plus `HEARTHKEY_WEB_URL` when it is set; with no public URL, or plain HTTP on anything but `localhost`, passkeys are off, `GET /status` and `GET /account/mfa` report `passkeysAvailable: false`, and every passkey route answers 409 `passkeys_unavailable`. Nothing stored is secret: a public key, the AAGUID and transports the authenticator reports about itself, the backup flags — `backup_state` is what lets the UI say "synced" against "this device only" — and the counter the specification asks a relying party to keep. A counter that did not move forward is the clone signal, and the assertion carrying it is logged and refused. Attestation is asked for as `none`, because this server has no policy about authenticator models and does not want the device-identifying data one would carry, and the user handle given to authenticators is the user's id bytes, which is opaque and carries nothing personal.

A passkey is accepted three ways: as the second step after a password (`/auth/mfa/passkey/options` then `/auth/mfa/passkey`, against the same challenge the password step left behind), as the whole sign-in (`/auth/passkey/options` then `/auth/passkey`, with no email and no password — a discoverable credential with user verification is possession plus a biometric or a PIN, so the session records `auth_methods: ["passkey"]` and a `mfa_at`), and as a step-up (`/auth/step-up/passkey/options` then `/auth/step-up/passkey`). The four `/auth` routes are unauthenticated by design: the whole protection is the ceremony, and the challenge behind it lives in `auth_challenges` with everything else half-finished, single use, five minutes, five attempts. The `challengeId` a passkey-first sign-in carries back is a lookup handle that authenticates nothing; presented as a bearer token it is `unauthorized` like any other string.

**Recovery codes** are the self-service answer to a lost phone: ten single-use codes of 80 bits each, shown once when the first factor is confirmed and replaced together, stored as SHA-256 hashes because that much entropy makes a slow hash unnecessary. They are written `xxxx-xxxx-xxxx-xxxx` from 32 lower-case alphanumerics (Crockford's base32 set, so no `i`, `l`, `o` or `u` to read back wrongly), and never digits only, because the CLI tells a recovery code from an authenticator code by shape. Using one signs in and says how many are left. Removing the last factor turns two-step verification off and takes the codes with it: they are the way back to a factor, not a factor of their own.

**Signing in becomes two steps.** `POST /auth/login` with a correct password answers, for someone who has a factor, `{"mfaRequired": true, "mfaToken": "hkm_…", "methods": [...], "expiresIn": 300}` and *no cookie and no session*: nothing a client holds after that step will authenticate anything. The challenge lives in `auth_challenges`, never in `access_tokens`, for the reason single-use links live in their own table — a half-finished login must not be resolvable as a session however the bearer middleware is later written — and a challenge token presented as a bearer is `unauthorized` like any other string. `POST /auth/mfa/totp`, `/auth/mfa/recovery` and `/auth/mfa/passkey` complete it and return the session the first step withheld. Five minutes, five attempts, single use: every wrong code counts against the challenge *and* against the per-credential backoff a wrong password pays, the fifth burns the challenge, and the person starts again from the password. Nothing locks an account.

A session records **how it was made**: `auth_methods` (`pwd`, `otp`, `passkey`, `recovery`) and `mfa_at`, which is what a project that requires two steps asks about. A CLI session inherits the methods and the moment from the browser session that approved it, because nothing more is proved at the approval. A password reset never removes a factor — if it did, the mailbox would be the only credential that mattered — so the second step still applies at the next sign-in.

**The instance can require it.** `requireMfa` in the instance settings is `off`, `admins` or `everyone`, and `PATCH /instance/settings` is where an administrator sets it. Turning it on signs nobody out and locks nobody out, the administrator who flips it included: a person it applies to who has no factor gets, from the password step, `{"mfaEnrollmentRequired": true, "mfaToken": "hkm_…", "methods": [...], "expiresIn": 300}` — a challenge of purpose `mfa_enroll` that the four `/auth/mfa/enroll/*` routes accept and nothing else does. They set an authenticator or a passkey up inside the sign-in and receive the session, and the ten recovery codes, at the end of it. There is no session before that point, so there is no half-signed-in state for the middleware to get wrong, and the two kinds of challenge are not interchangeable in either direction. Accepting an invitation is the same path, because a new account is subject to the policy like any other. `admins` is judged on the role in force, the person's own or the wider one a group hands them. While the policy applies, removing the last factor is 409 `mfa_required_by_policy`; the way out of a lost factor is an administrator's reset, not a removal. Nothing is cached, so a change of level lands on the next sign-in, and `GET /account/mfa` reports `requiredByPolicy` so a person is told before they try.

**Losing everything.** `POST /users/{id}:reset-mfa` is an instance administrator removing every factor from somebody who has lost them all: the authenticator, every passkey and the recovery codes go, every session and every half-finished sign-in with them, `user.mfa_reset` is recorded and a notice with no link in it goes to the address. The password is untouched, the administrator is expected to have checked who is asking, and under enforcement the person enrols again at their next sign-in. It is refused for your own account, as disabling and deleting are. For the only administrator, who cannot sign in to ask, `hearthkey-server -reset-mfa EMAIL` does the same directly on the database (see When nobody can sign in).

**An organization can require it; a project cannot.** Each level governs its own: the instance's `requireMfa` covers its administrators or every person, and an organization's (see Organizations) covers its own administrators or everyone acting in it. At sign-in a person must take a second step if the instance requires it of them or any organization they hold a membership of does, directly or through a group, and one who has no factor enrols inside the login flow exactly as above, so nobody is locked out; `GET /account/mfa` reports `requiredByPolicy` for any level, and removing the last factor is then 409 `mfa_required_by_policy`. At an organization's door — every route under a project it owns — a person whose session has no `mfa_at` while its requirement applies to them is answered 403 `mfa_required_by_organization`, naming the organization in its params. The comparison happens after the caller's membership has been resolved and before anything in the project is read: somebody who holds no membership is still told there is no such project, and somebody who does is told why they may not come in rather than shown what is inside; the session still works everywhere else, and signing in again with a second step fixes it. The project stays in `GET /projects` with `mfaRequiredBy` (`organization`, `instance` or null: the level that requires a second step of the caller there) and `mfaRequired`, true only for the session the door refuses, so a client can explain the door instead of hiding it. Machine identities are exempt — their credential is already a generated secret exchanged for a short-lived token, and there is no second step one could take. Nothing is cached, so a requirement turned on or off lands on the next request. A project in no organization has no door: it resolves exactly as it did before organizations.

**Step-up.** Adding or removing a factor, regenerating recovery codes, changing the password and changing the address all require the session itself to have re-proved who is holding it within the last ten minutes: `POST /auth/step-up` with the current password, plus a code when an authenticator is enrolled, or `POST /auth/step-up/passkey` with an assertion, sets `stepped_up_at` on that session row. A guarded route answers 403 `step_up_required` with the methods that would satisfy it, and one dialog can ask and retry. It is in addition to the `currentPassword` those routes already take, and it is what stops a borrowed unlocked laptop from quietly adding the borrower's factor. Someone with no factor passes straight through, because the current password is the most they could be asked for.

### Photos

A person may have one profile photo, and it lives in Postgres, inside the backup that already matters, rather than on a volume or in an object store: a few tens of kilobytes each, with no second service to run.

**What is stored is not what was uploaded.** `PUT /account/photo` takes the image as the request body, caps it at 5 MiB, decides the format by sniffing the first bytes rather than by believing `Content-Type`, refuses anything but JPEG, PNG and WebP (SVG and GIF included), reads the header alone to refuse more than 8,192 pixels on a side before a decoder allocates anything, and then decodes, crops the largest centred square, scales it to 256 by 256, flattens transparency onto white and writes a JPEG at quality 85. Only that result is kept. Re-encoding is the security control rather than a nicety: it drops EXIF, including the GPS position a phone embeds, it guarantees that what is served is bytes this server produced, and it bounds what one person can put in the database. Decoding is the standard library plus `golang.org/x/image/webp`, both pure Go, so the static build is unaffected; the upload is also the one API route whose body is not JSON, so it sits outside the content-type check with its own, and, like every other write, behind the same-site check when the session is a cookie.

`GET /users/{id}/photo` serves it to anyone with a token, as `image/jpeg` with `X-Content-Type-Options: nosniff` and `Content-Disposition: inline`. Every user shape carries `photoUrl`, which is `/api/v1/users/<id>/photo?v=<first eight hex characters of the hash>` or null, and because a changed photo is a changed URL the response is the one exception to `no-store`: `private, max-age=31536000, immutable`. A person with no photo has a null `photoUrl` and a client draws their initials instead. `DELETE /account/photo` removes your own, an instance administrator can remove anyone's, which is the whole of moderation, and deleting a person takes their photo with the rest of what identifies them.

### Permissions

A role is a named list of rules, and a rule says that on one *subject* these *actions* are allowed — or forbidden, when the rule is `inverted` — optionally only where its *conditions* hold. This is Infisical's permission document, which in turn is the rule format of the CASL library; the same JSON is stored and served:

```jsonc
[ { "subject": "secrets",
    "action": ["describeSecret", "readValue"],
    "conditions": { "environment": {"$in": ["dev", "staging"]},
                    "secretPath": {"$glob": "/jellyfin/**"} } },
  { "subject": "secrets", "inverted": true,
    "action": ["readValue"],
    "conditions": { "secretName": {"$glob": "*_ROOT_*"} } } ]
```

The subjects are `secrets` (`describeSecret`, `readValue`, `create`, `edit`, `delete`, narrowed by `environment`, `secretPath` and `secretName`), `secret-folders` (`read`, `create`, `edit`, `delete`, narrowed by `secretPath` only: a folder is the project's, in no environment, and whatever a folder change does to the secrets inside it is judged per environment as `secrets`) and, with no conditions, `environments`, `member`, `identity` and `groups` (the four plus `grant-privileges` on those three membership subjects), `role`, `project` (`edit`, `delete`) and `audit-logs` (`read`, reserved until a stored audit log exists). The operators are `$eq`, which is also what a bare string means, `$neq`, `$in` and `$glob`, and every condition in a rule must hold. In a glob, `*` matches any run of characters within one `/`-separated segment and `**` as a whole segment matches any number of segments, including none, so `/jellyfin/**` matches `/jellyfin` and everything below it.

**An action is allowed when at least one allow rule matches it and no forbid rule does**, so the order of the rules never changes a verdict, within a role or across the roles and privileges one caller holds. That is stricter than CASL's last-match-wins and differs from it only where an allow follows a matching forbid. A document may name subjects and actions this server does not have: they are kept on write and ignored on evaluation, so a role imported from Infisical round-trips and starts meaning more as features arrive. An unknown condition key or operator is refused instead, with `permissions_invalid` naming the rule's `index` and a `reason`, because ignoring one would silently widen the rule it was written to narrow. The reasons are a fixed set, since a role editor shows the raw one: `not_an_array` (the document is not a list of rules, and then there is no `index`), `not_an_object`, `subject_invalid`, `action_invalid`, `inverted_invalid`, `unknown_field` (a key on a rule other than the four), `conditions_invalid`, `condition_invalid`, `unknown_condition`, `unknown_operator` and `value_not_string`; an instance privilege adds `not_grantable`.

The built-in roles are Go values rather than rows, so they gain the right actions when a new subject ships and cannot be edited into something surprising: `admin` (Admin) is every action on every subject, including granting; `member` (Developer) is everything on secrets and folders and reading the rest; `viewer` (Viewer) reads; `no-access` (No access) grants nothing and is the base for a membership that only carries extra privileges. Those four slugs are reserved, and so is `custom`, which is the marker a membership names a custom role with (`role_slug_reserved`). A **custom role** is a row of its project (`project_roles`): a name, a slug unique there, a description and one permission document, edited and deleted through `…/roles`, and named by a membership as `{"role": "custom", "customRoleId": "…"}` or by its own slug. An organization's custom roles are rows of the organization instead, in the same grammar, usable in its memberships' project roles and on direct memberships of any project it owns; a project's own stay usable only there, and a name that both have resolves to the project's own. The store refuses an assignment of a custom role anywhere it may not be used (`role_not_found`). A role a membership still names cannot be deleted (`role_in_use`, with the count), because deleting it would take somebody's access away without anybody saying so.

**Every built-in role but `admin` can be hidden**, which removes a choice and never access. An instance administrator hides one for every project (`hiddenBuiltInRoles` in the instance settings) and anyone with `role: edit` hides one for their own project (`projects.hidden_roles`); an organization hides some for every project it owns and for its memberships' project roles (its policy's `hiddenRoles`). What is hidden is the union of the three lists and each wider one is a ceiling, so a project can hide more and answers `role_hidden` when it tries to show what the instance or its organization hides; `hiddenBy` names the widest level that hides it (`instance`, `organization` or `project`). A hidden role is still listed, still means what it meant, and still resolves for whoever holds it — **no resolution query reads either list** — but it cannot be newly assigned, from the membership routes or from an invitation's projects (`role_hidden`, naming the role); a `PATCH` that replaces the set may keep one the membership already has. `admin` cannot be hidden at either level (`role_cannot_be_hidden`), because project creation, `:join` and the `last_admin` guard all depend on it. All of this is `internal/authz`, which has no HTTP, database or store in it and is the only place a rule is read: what it needs from storage is passed in or asked through a small interface. It answers the instance questions too — whether a document may be granted as an instance privilege, and whether a caller may create a project — which is what `POST /projects` and `canCreateProjects` are.

**A caller's rules are resolved once per request, from their memberships.** A membership attaches one principal — a person or a machine identity — to one project and carries one or more role slugs and any number of additional privileges; `authz.Resolve` reads the ones whose window contains now and expands them into a flat rule list, and a forbid rule anywhere in it wins, so the order the roles and privileges were read in never changes a verdict. Nothing is cached, because a membership that is removed has to take effect on the caller's next call and there is no invalidation to get wrong; it is one indexed query. Holding a membership that carries nothing is not the same as holding none: the first is a member who may do nothing, the second a stranger, who is told the project does not exist. `GET /projects/{project}/permissions` hands a client the caller's own resolved rules so it can decide what to offer, and never anybody else's.

An **additional privilege** is a rule list attached to one membership rather than to a role: "this identity may also read `/shared/**`". It exists so that a one-off grant needs no one-off role, and it is what a `no-access` membership is for — a machine identity that needs two folders of one environment is a member with nothing and two privileges. A row carries a `slug`, unique on the membership, the same document a role carries, and the same five temporary fields, and it is resolved in the query that reads the role assignments. Expiry is a filter in that query rather than a job, so a privilege stops granting the moment its window closes and the row stays, marked, until somebody removes it.

**A role assignment and a privilege can both be temporary**: the request carries a `temporaryRange` (`30m`, `4h`, `7d`; `model.ParseTemporaryRange` is the one grammar) and the server derives the window from its own clock, never from the request. Every query that decides access filters on that window against a moment the service passed in, so an expired grant simply stops matching, with no job to have run and nothing to restart; the row stays and is listed with `expired: true`. An assignment that a `PATCH` resends unchanged — the same role for the same range — keeps the window it is already running, because the page sends the whole set and restarting the clock there would silently extend a grant whenever an unrelated role was edited. Assigning a role, changing one, and writing or revoking a privilege all need `grant-privileges` on the membership's subject (`member`, `identity` or `groups`); editing a role itself needs `role: edit`. `POST …/permissions:check` answers the other direction — why a named principal can or cannot do something — with the verdict, a reason and every matched rule, each naming the role or privilege it came from, whether that is held directly or through a group, and where the rule sits in that document.

A handler asks that rule list one of two questions. About something it already holds — may this caller edit this folder — it asks in Go, building the resource with `authz.SecretResource`, `authz.SecretsAtResource` or `authz.FolderResource` rather than by hand, because a condition on a key the question does not carry never holds and a hand-made resource would make a forbid rule fail to forbid. About rows it has not read yet — which secrets may they see — it hands the store a `Scope`, and the rules become part of the query. A change to a whole subtree (a folder move, a recursive delete) is the second kind asked as a count: how many rows of the subtree fall outside the scope, where they are and, for a move, where they are going.

**A caller's rules are part of the query that reads the rows, not a pass over its answer.** The rules for one subject and one action become a `store.Scope`, which `internal/store/predicate.go` compiles into `(allow₁ OR allow₂ …) AND NOT (forbid₁ OR …)` over the folder path, the secret key and the environment slug; no allow rule compiles to `FALSE`, so a caller who may read nothing fetches nothing. Equality, `$neq` and `$in` are themselves. A glob that is a literal prefix followed by `/**` is an equality plus a `LIKE`, so a subtree stays a range of the path index; any other glob is an anchored regular expression in which `*` is any run of characters inside one segment, `**` as a whole segment crosses segments, and everything else is escaped, so a rule that says `A.B` means the key `A.B` and not `AxB`. Everything a rule carries is a bind parameter: no part of a rule is ever written into a statement. The glob table in `internal/model/globtest` is run through `model.MatchGlob`, through that regular expression and through Postgres, a property test and a fuzz target compare the first two over random globs, and one database-backed test runs a table of permission documents through both the evaluator and the compiled query and requires the same rows.

### Licence

Organizations, and the features that come after them, are enterprise code in `ee/` and run only while a licence is in force. Everything else, identities, groups and RBAC included, needs none. A licensed feature is asked about by its own named check — `features.organizations` on `GET /status`, `OrganizationsEnabled()` in the code — never by a tier. For now every check is true while a licence is in force and false otherwise. A licence state may refuse growth, never access, enforcement or a way out: nothing licensed stops working, can no longer be enforced or can no longer be removed because a licence lapsed.

An instance administrator enters a licence key on the licence page (`PUT /instance/license`), or the operator sets `HEARTHKEY_LICENSE_KEY`, which wins over a stored key and makes `PUT` and `DELETE` answer 409 `license_read_only`. A stored key is sealed under the data key, bound to this instance's id, like an authenticator secret. The key is bound by the licence service to the instance id in `instance_settings` the first time it checks in; moving a licence to another instance is done on the licence portal, and restoring the database elsewhere brings the instance id, and so the binding, with it.

**States.** Computed from the stored lease and the clock whenever they are asked, never by a job.

| State | When | Behaviour |
| --- | --- | --- |
| `community` | No key | Every feature check is false; nothing is contacted |
| `licensed` | A lease that verifies, with `validUntil` and `subscriptionEndsAt` both ahead | Every feature check is true |
| `grace` | Up to 30 days after the earlier of `validUntil` and `subscriptionEndsAt`, or after the licence service answered `license_revoked` | As licensed; `graceEndsAt` says when it lapses |
| `lapsed` | After grace; a key with no lease that verifies; the key removed while licensed things still exist | Growth refused with 403 `license_required`; access, enforcement and every way out kept |

**Check-in.** At start, then every 24 hours, moved by up to an hour either way, and on demand from the licence page (`POST /instance/license:check-in`); installing a key checks in at once. A check-in is an HTTPS `POST` to the licence service address compiled into the server (`HEARTHKEY_LICENSE_SERVICE_URL` overrides it, for testing against a stand-in) at the path `/v1/check-in`, through `HTTPS_PROXY` when one is set. An instance with no key never contacts anything. The request is `Content-Type: application/json` and is exactly this, with no other field:

```json
{
  "licenseKey": "the key as entered",
  "instanceId": "8a0e5b8e-3c1f-4b47-9a51-0f6c2d1e7a90",
  "serverVersion": "0.1.0",
  "counts": {
    "organizations": 0,
    "activePeople": 12,
    "identities": 4
  }
}
```

`organizations` is the live organizations, `activePeople` the people whose account is active (instance-level and owned alike: a seat is a person), `identities` the machine identities, which are counted and are not seats. The counts are reported, not enforced. No name, address, hostname, project, secret or anything else about the instance is ever sent.

**Lease.** The service accepts a check-in with 200 and:

```json
{
  "lease": {
    "payload": "<standard base64 of the lease JSON, exactly the bytes that were signed>",
    "signature": "<standard base64 of the 64-byte Ed25519 signature over those bytes>"
  }
}
```

The payload, once decoded, is:

```json
{
  "licenseId": "lic_01J9Z…",
  "instanceId": "8a0e5b8e-3c1f-4b47-9a51-0f6c2d1e7a90",
  "features": ["organizations"],
  "limits": {},
  "subscriptionEndsAt": "2027-10-01T00:00:00Z",
  "validUntil": "2026-10-08T12:00:00Z",
  "issuedAt": "2026-10-01T12:00:00Z"
}
```

Times are RFC 3339. `validUntil` is seven days after `issuedAt`. `features` names what the licence carries; until licences are split, every feature check is true while a licence is in force, whatever it lists. `limits` is reserved for a seat count that could be enforced offline, and is kept and not read. The server verifies the signature against the Ed25519 public keys compiled into it before it reads a byte of the payload, refuses a lease signed by any other key and a lease whose `instanceId` is not its own, and needs `licenseId`, `instanceId`, `subscriptionEndsAt`, `validUntil` and `issuedAt` present. A signing key is rotated by shipping a release that trusts the old key and the new one. The lease is stored in `instance_settings` and every licence question between check-ins is answered from it, offline.

**Error answers.** The service refuses a check-in with a non-200 status and:

```json
{"error": {"code": "license_invalid", "message": "a sentence for the log"}}
```

| Code | Means | The server |
| --- | --- | --- |
| `license_invalid` | The key is unknown, malformed or no longer valid | Installing: 400 `license_invalid`, nothing stored. Otherwise the stored lease keeps aging |
| `license_bound_elsewhere` | The key is bound to another instance id | Installing: 409 `license_bound_elsewhere`, nothing stored. Otherwise the stored lease keeps aging |
| `license_revoked` | The licence was revoked | Installing: 400 `license_invalid`. Otherwise grace starts now (`revokedAt`), whatever the lease had left, until a later check-in gets a lease again |

Any other answer — another status or code, a body that is not one of these shapes, a lease that will not verify, no answer within 30 seconds, no connection at all — is 502 `license_service_unreachable` where somebody is waiting, and otherwise leaves the stored lease aging. Every check-in is counted in `hearthkey_license_check_ins_total` by outcome (`ok`, `invalid`, `bound_elsewhere`, `revoked`, `unreachable`, `lease_refused`) and recorded through the audit sink as `license.checked_in` or `license.check_in_failed`; installing and removing a key are `license.installed` and `license.removed`, and the first check-in to find the instance in grace or lapsed records `license.grace_started` or `license.lapsed`. Events name the licence by its `licenseId`, never by its key.

**Development licence.** For development only, never in production. A server trusts the compiled-in keys and nothing else; a build made with the `devlicense` Go build tag (`go build -tags devlicense`) also trusts one Ed25519 public key named by `HEARTHKEY_DEV_LICENSE_PUBLIC_KEY` (standard base64, 32 bytes), and logs a warning at start that it does. Any other build ignores that variable, and a test holds it to that. `ee/cmd/hearthkey-dev-license` is the matching stand-in for the licence service: it makes a key pair on first run and keeps the private seed in `.dev-license.key` (mode 0600, gitignored, never committed), prints the public key with `-public-key`, and answers `POST /v1/check-in` as above with a lease for whatever instance asks, `features: ["organizations"]`, valid seven days on a subscription that runs a year, for any non-empty key (an empty one is `license_invalid`). `make dev-license` runs it on `127.0.0.1:18090` (`DEV_LICENSE_ADDR`); `make run-licensed` runs the server from `.env` built with the tag, trusting that key, checking in there, with `HEARTHKEY_LICENSE_KEY` set to `hk-dev-licence` (`DEV_LICENSE_KEY`; `make run-licensed DEV_LICENSE_KEY=` leaves it unset so that a key is entered on the licence page instead). The server checks in at start and is licensed, with `features.organizations` true on `GET /status`, while the stand-in answers.

### Organizations

An organization is a delegated instance inside the instance: it owns projects, has its own administrators, and has a policy that binds everyone acting inside it, however their access arrived. It is enterprise code (`ee/organizations`, `ee/server`) running on the open schema, and organizations grow only while the licence lets them (`OrganizationsEnabled()`): creating or restoring one, joining one, placing or moving a project into one, inviting its people and creating its identities and groups, transferring anything into one, adding its memberships, project roles, privileges and external members, creating or editing its custom roles, and editing its policy and guardrails (loosening included) answer 403 `license_required` (`{"feature": "organizations"}`) otherwise. Reading, every access path, all enforcement (two-step, caps, guardrails, hidden roles, keeping external members out), all work inside its projects, every reduction (removing memberships, privileges, roles and guardrails, disabling and deleting people, deleting identities and groups, resets) and every way out — moving a project out, transfers out, leaving, deleting, purging — never depend on the licence. `ee/server`'s lapse matrix test lists every organization route with what a lapse does to it.

An organization membership is a `memberships` row with `organization_id` in place of a project, held by a user, an identity or a group, carrying organization roles: `admin` (the organization, its people, identities, groups, roles, policy and creating projects in it; no project's contents), `member` (reading the organization, its people and its policy) and `no-access` (nothing). They are Go values in `internal/authz`, read against the organization's own subject table, and never make anybody a member of a project. Whoever holds none and does not administer the instance is answered 404 `organization_not_found` on every route below, so a slug cannot be probed; a member lacking the permission is 403 `permission_denied`. An instance administrator sees that every organization exists, reads it and its projects, and deletes, restores and purges organizations without joining; changing anything else in one needs `:join`, which gives them its `admin` role and is recorded as `organization.joined_by_admin`. An organization keeps one non-temporary administrator who is an active person (`last_admin`).

**Roles and inherited access.** An organization membership carries two kinds of grant, told apart by `target` on the row. Its organization roles (one permanent, beside temporary ones) and organization privileges (`project: create`, `identity: create`, optionally temporary) govern the organization. Its **project roles** — built-in project roles and the organization's custom roles, each optionally temporary — and its project privileges apply in every live project the organization owns, as if held there directly: "the platform group is viewer in every Acme project" is one membership with `projectRoles: [viewer]`. Resolving a caller in a project is one query over the project's own memberships and its organization's, held directly or through a group, taking only the second kind's project grants; an organization role alone makes nobody a member of a project, so an organization administrator with no project roles is told `project_not_found` there like any stranger. The door is asked once membership is settled, and everything is expanded into one flat rule list — built-in roles from Go, custom roles of the project and of the organization by id, the windows filtered in the query — which the SQL compiler takes as it takes any other. Asking at the organization is the same without the project half. Granting there needs `grant-privileges` on the principal's subject, with no comparison against what the granter holds, so an organization administrator may give themselves project roles: it is recorded like any grant and every project lists it as inherited. Inherited project roles never count towards a project's last administrator. Adding a membership, a project role or a privilege, and creating or editing a custom role, need the licence; taking any of them away never does. Membership, role and privilege events at an organization are the project ones, carrying `organization`.

**The door.** Every route on an organization, and every route under a project it owns, asks its policy after the caller's membership is settled: while its `requireMfa` applies to them (`everyone`, or `admins` and they hold its `admin` role), a session with no second step is 403 `mfa_required_by_organization` naming the organization. The session still works everywhere else, and signing in again with a second step fixes it; at sign-in the same requirement walks a person with no factor through enrolment, for every organization they hold a membership of, directly or through a group. Turning `requireMfa` on from a session it would refuse is refused with the same code. Then, by age: a person's session signed in longer ago than its `sessionMaxLifetime` is 403 `organization_session_expired`, and a machine token older than its `identityTokenTtl` is 403 `organization_token_expired`, each naming the organization, each fixed by signing in again, and neither touching the session anywhere else; shortening a cap is never refused, even below the caller's own session. A project in no organization has no door.

**Session and token caps.** The organization's own people are issued browser and CLI sessions with the shorter of the instance's and its `sessionIdleTimeout` and `sessionMaxLifetime`, and its own identities tokens with the shorter `identityTokenTtl` (`expiresIn` says which); the caps are read again on every request, so a session past a cap shortened since stops working everywhere at once (401 `unauthorized`), as an expired one does. A cap longer than the instance's is 400 `policy_exceeds_instance`. Caps, guardrails, hidden roles and every other piece of enforcement hold whatever the licence says.

**Guardrails** are named, forbid-only rule lists in the project grammar that an organization binds every principal of one kind with (`appliesTo`: `users`, `identities` or `all`) in every project it owns, however their access arrived: they are appended after everything else the principal holds there, a forbid wins, the compiled queries read them as the evaluator does, and the explainer names them `guardrail:<organization>/<slug>`. They never apply to administering the organization itself, so it cannot lock its own administrators out of undoing one.

**Projects.** `POST /projects` with `organizationId` creates a project in an organization (its `project: create`). `PATCH /projects/{project}` with `organizationId` moves one in (its `project: create` beside the project's `project: edit`; 409 `external_members_not_allowed` while the project has instance-level members and the organization keeps them out) or out with `null` (its `organization: edit`; 400 `principal_out_of_scope` with `users`, `identities` and `groups` counts while the organization's own principals are direct members). From one organization to another is two moves: straight across is 400 `principal_out_of_scope`. Each move records `project.organization_changed`, and every event about something inside an organization's project carries `organization`.

**Owned people, identities and groups.** A user, a machine identity or a group is instance-level or owned by one organization (`organization_id`), set when it is made and changed only by a transfer. **Confinement** makes that mean something, whatever the licence says: a principal an organization owns holds memberships only in it and on its projects and sits only in its groups; an instance-level group holds only instance-level principals; only instance-level users and groups hold an instance role or an instance privilege. Every write that attaches a principal — a membership at any level, a seat in a group, an instance role or privilege, a project moving between scopes — asks it in the store, in the write's own transaction, with the principal's row and the place's owner locked against a transfer or a move beside it, and is refused with 400 `principal_out_of_scope`; a property test runs random writes, one after another and many at once, and checks with one SQL statement that nothing breaks it. An instance-level principal given a membership of an organization or one of its projects, or a seat in one of its groups, is an **external member**: while the organization's `allowExternalMembers` is off that is 409 `external_members_not_allowed`, and turning it off removes nobody. Adding an external member is growth, so it needs the licence. A person an organization owns is invited through its routes, gets one membership of it (their home, carrying the role they were invited with, `member` by default) and no instance membership, signs in like anybody else, creates projects only in it, and cannot leave it (`:leave` and deleting the home membership are 400 `principal_out_of_scope`). Owned identities and groups have no home membership. The invitation, its page and its message name the organization; the link is returned whether or not a message went out, as every invitation's is. Disabling or deleting the last administrator of an organization is 409 `last_admin`, as for the instance. A project whose organization is deleted is not restored (404 `organization_not_found`) until the organization is restored, or purged, which lets it go to the instance. Events about something an organization owns carry it.

**Transfers** are an instance administrator's alone (`POST /users/{id}:transfer`, `/identities/{id}:transfer`, `/groups/{id}:transfer`, `{"organizationId": uuid | null}`). Into an organization needs the licence and is refused with 409 `principal_has_outside_access` (`memberships`, `privileges`, `groups`, `instanceAdmin`, and for a group `members` the organization would not take) while the principal reaches anything outside it, an instance administrator included; a person's instance membership is replaced by a membership of the organization with role `member`. Out to the instance is a way out and never needs the licence: what the principal holds in the organization stays, as an external member's, which an organization keeping external members out refuses (409 `external_members_not_allowed`); a person is given the instance role `member`, and a group still holding the organization's own people is 400 `principal_out_of_scope` with `members`. Straight from one organization to another is 400 `principal_out_of_scope`, to where it already is 400 `nothing_to_change`. Each records `user.transferred`, `identity.transferred` or `group.transferred` with where it went and where it came from.

**Directory.** `GET /directory/users` keeps its gate and is scoped in the query: an instance administrator finds everybody, a person an organization owns finds its people and its external members, and anybody else finds the instance-level people and the people of every organization they hold a membership of. `GET /identities` lists, beside the caller's own, the identities of the organizations where they hold `identity: read`.

| Method and path (enterprise) | Who | Purpose |
| --- | --- | --- |
| `GET /organizations` | any token | The organizations the caller holds a membership of, directly or through a group, each with `roles`, `privileges`, `projectRoles`, `viaGroups`, `isMember`, `counts` (`projects`, `users`, `identities`, `groups`), `deletedAt` and `createdBy`, and beside them `license` (`state`, and `lapsesAt` in grace) for a banner. An instance administrator may ask for `?all=true`: every organization, deleted ones included, each with `admins`. `?search=` keeps those whose `name` or `slug` contains it |
| `POST /organizations` | user with `organization: create` | `name`, optional `slug` (suggested from the name), `description`, `firstAdmin` (`{"type": "self"}` by default, `{"type": "user", "id": …}` for an active instance-level user, or `{"type": "email", "email": …}`, which invites a new person the organization owns as its administrator in the same transaction) and `sendMail` for that invitation (true by default) → `{organization, invite}`, `invite` being what `POST /users` answers for the emailed administrator and null otherwise. 409 `organization_slug_taken`, 409 `email_taken` |
| `GET /organizations/{org}` | `organization: read`, or instance admin | One organization by id or slug |
| `PATCH /organizations/{org}` | `organization: edit` | `name`, `slug`, `description` |
| `DELETE /organizations/{org}` | `organization: delete`, or instance admin | Soft delete with `?confirm=` the slug; 409 `organization_not_empty` with the counts while it owns anything live |
| `POST /organizations/{org}:join` | instance admin | Give yourself its `admin` role, recorded |
| `POST /organizations/{org}:restore` | instance admin | Bring a deleted one back, optionally `{"slug": "new-slug"}` |
| `POST /organizations/{org}:purge` | instance admin | Destroy a deleted one and its memberships, with `?confirm=` the slug; deleted projects it still owned become instance-level |
| `POST /organizations/{org}:leave` | member | Give up your own membership. The last administrator may not, and nor may a person the organization owns (400 `principal_out_of_scope`) |
| `GET /organizations/{org}/projects` | `organization: read`, or instance admin | Its live projects, each as `GET /projects` renders it for the caller (`isMember`, `roles`); `?search=` |
| `GET /organizations/{org}/policy` | `policy: read` | `requireMfa`, `sessionIdleTimeout`, `sessionMaxLifetime`, `identityTokenTtl` (seconds, null for the instance's own), `allowExternalMembers`, `hiddenRoles`, `externalMemberCount`, `instanceLimits` |
| `PATCH /organizations/{org}/policy` | `policy: edit` | Any of those settings; a null duration puts back the instance's. A duration is 300 seconds or more (`setting_invalid`) and at most the instance's (`policy_exceeds_instance` with `setting` and `max`); `hiddenRoles` takes `member`, `viewer`, `no-access` (`role_cannot_be_hidden` for `admin`). Each setting changed records `organization.policy_updated` |
| `GET · POST /organizations/{org}/guardrails` | `policy: read` · `policy: edit`; POST needs the licence | Its guardrails by slug, each with `slug`, `name`, `description`, `appliesTo` (`users`, `identities` or `all`), `permissions`, `createdBy`; `?search=`. A body names `slug`, `appliesTo` and `permissions` (the project grammar, every rule `inverted`: 400 `guardrail_allows` with the rule's `index` otherwise), and optionally `name` (the slug by default) and `description`. 409 `guardrail_slug_taken`. Records `guardrail.created` |
| `GET · PATCH · DELETE /organizations/{org}/guardrails/{slug}` | `policy: read · edit · edit`; PATCH needs the licence | One guardrail (404 `guardrail_not_found`); change any of its fields, loosening included, which records `guardrail.updated`; delete it, never refused by the licence, which records `guardrail.deleted` |
| `GET /organizations/{org}/users` | `member: read`, or instance admin | Its people: the ones it owns, then its external members (instance-level people holding a membership of it or of one of its projects, or a seat in one of its groups), each by name, as `GET /users` rows with `instanceRole` null, its own groups only, `canCreateProjects` and `canCreateIdentities` answered in the organization, and `external`. Somebody who cannot `member: edit` there sees name, address, status, second factors and `external`, with no last login, invitation expiry, groups or answers. `?status=`, `?search=`, `?external=true\|false` |
| `POST /organizations/{org}/users` | `member: create`, or instance admin; licence | Invite a person the organization will own: `email`, `orgRole` (`admin`, `member` or `no-access`; `member` by default), `groups` (its own), `projects` (its own, checked as `POST /users` checks them), `sendMail` → as `POST /users`, the person as one of its people. `instanceRole` is 400 `field_not_supported` |
| `GET · PATCH /organizations/{org}/users/{id}` | `member: read · edit`, or instance admin | One of its people. PATCH takes `status`, `firstName`, `lastName`, `email`; `instanceRole` is 400 `field_not_supported`, and an external member's account is not the organization's (403 `permission_denied`, but for an instance admin) |
| `DELETE /organizations/{org}/users/{id}` | `member: delete`, or instance admin | As `DELETE /users/{id}`, for a person it owns |
| `POST /organizations/{org}/users/{id}:resend-invite` | `member: edit`, or instance admin | As on `/users`, for a person it owns |
| `POST /organizations/{org}/users/{id}:reset-password` | `member: edit`, or instance admin | As on `/users`, for a person it owns |
| `POST /organizations/{org}/users/{id}:reset-mfa` | `member: edit`, or instance admin | As on `/users`, for a person it owns |
| `GET · POST /organizations/{org}/identities` | member · `identity: create`, or instance admin; POST needs the licence | The identities it owns that the caller manages (all of them with its `identity: read`, else the ones they made); make one it owns, `{name}` |
| `GET · PATCH · DELETE /organizations/{org}/identities/{id}` | its `identity: read · edit · delete`, or the maker | As on `/identities`; one it does not own is 404 `identity_not_found` |
| `POST /organizations/{org}/identities/{id}/rotate` | its `identity: edit`, or the maker | As on `/identities` |
| `GET · POST /organizations/{org}/groups` | `groups: read · create`, or instance admin; POST needs the licence | Its groups; make one it owns (an `instanceRole` is 400 `principal_out_of_scope`) |
| `GET · PATCH · DELETE /organizations/{org}/groups/{id}` | `groups: read · edit · delete`, or instance admin | As on `/groups`; one it does not own is 404 `group_not_found` |
| `GET · POST /organizations/{org}/groups/{id}/members` | `groups: read · edit`, or instance admin | As on `/groups`: its own principals and external members (400 `principal_out_of_scope`, 409 `external_members_not_allowed`; adding an external member needs the licence) |
| `DELETE /organizations/{org}/groups/{id}/members/{memberId}` | `groups: edit`, or instance admin | As on `/groups` |
| `GET · POST /organizations/{org}/memberships` | its `member`, `identity` or `groups: read` · plus `create` and `grant-privileges`; POST needs the licence | Who holds what in the organization, oldest first, each with its organization `roles`, its `projectRoles`, `external` and `scope` `organization`; `?type=`, `?search=`, `?role=` (an organization role or a project role) and `?external=true\|false`. A body names the principal, its `roles` (the organization roles `admin`, `member`, `no-access`: exactly one permanent, beside temporary ones; 400 `setting_invalid` with `setting` `roles` otherwise) and optionally `projectRoles` (built-in project roles and the organization's custom roles, each optionally temporary), which apply in every project it owns. A principal another organization owns is 400 `principal_out_of_scope`; an instance-level one is an external member (409 `external_members_not_allowed` when it keeps them out) |
| `GET · PATCH · DELETE /organizations/{org}/memberships/{id}` | `read` · `grant-privileges` · `delete` on the principal's subject there | One membership; replace its `roles`, its `projectRoles` or both (a PATCH that adds anything needs the licence, one that only takes away never does); take it away. 409 `last_admin` for the organization's last permanent administrator, and a person's home membership is 400 `principal_out_of_scope` |
| `GET · POST /organizations/{org}/memberships/{id}/privileges` | `read` · `grant-privileges` on the principal's subject there; POST needs the licence | Its privileges, each with `target`: `scope` for one on the organization (exactly one rule granting `project: create` or `identity: create`; anything else is `permissions_invalid` with `not_grantable`), `projects` for a project document applied in every project it owns |
| `PATCH · DELETE /organizations/{org}/memberships/{id}/privileges/{slug}` | `grant-privileges` on the principal's subject there; PATCH needs the licence | Change one (`target` cannot change: 400 `field_not_supported`) or revoke it |
| `GET · POST /organizations/{org}/roles` | its `role: read · create`; POST needs the licence | Its roles: `admin`, `member` and `no-access` first (`builtIn`, `scope` `organization`), then its custom roles by slug (`scope` `project`, `organization` set), one paged sequence; `?search=`. A custom role uses the project grammar and is usable in its memberships' `projectRoles` and on direct memberships of any project it owns |
| `GET · PATCH · DELETE /organizations/{org}/roles/{slug}` | its `role: read · edit · delete`; PATCH needs the licence | One role; change or delete a custom one (its own roles are read-only, and `hidden` is 400 `field_not_supported`). 409 `role_in_use` with the count while anything names it |
| `GET /organizations/{org}/permissions` | member | The caller's own organization rules and roles, resolved |
| `POST /organizations/{org}/permissions:check` | its `member: read` | Why a principal can or cannot do something there: `on` an organization subject, the address fields empty (400 `field_not_supported`), each matched rule's `via` `direct` or `group:<slug>` |
| `POST /users/{id}:transfer` | instance admin | `{"organizationId": uuid \| null}` → the person as `GET /users/{id}` has them. See Transfers above |
| `POST /identities/{id}:transfer` | instance admin | The same for an identity → the identity |
| `POST /groups/{id}:transfer` | instance admin | The same for a group → the group |

## Web UI

The UI is developed and released separately in [hearthkey/hearthkey-frontend](https://src.rnda.dev/hearthkey/hearthkey-frontend) and embedded into this binary at build time, so a release is one file. The pinned UI version lives in `FRONTEND_VERSION`.

```sh
make ui         # download that release into internal/web/dist (uses gh if installed, else curl)
make ui-local   # or build ../frontend from source and bundle that
make build      # embeds whatever is in internal/web/dist
make ui-clean   # back to the placeholder page
```

Without a bundled UI the server still runs and serves a placeholder page on non-API paths. `HEARTHKEY_STATIC_DIR` overrides the embedded UI with a directory on disk, which is handy when iterating on a frontend build. `GET /api/v1/status` reports the bundled UI version.

When the UI runs somewhere else, set `HEARTHKEY_WEB_URL` to its origin (for development, `http://localhost:5173` with `pnpm dev` in the frontend repo, which proxies `/api` back here). Non-API requests then redirect there, status reports it as `webUrl`, and the CLI opens its browser login links there. The UI must reach the API on its own origin (the Vite dev server proxies `/api`; a separate host must do the same), because the session cookie is `SameSite=Strict` and is not sent cross-site.

Bumping the UI is a one-line change to `FRONTEND_VERSION` and a new server tag.

## Mail

`mail.Mailer` (`internal/mail`) is the only thing a service or handler may call to send mail; nothing calls `Sender.Send` or `net/smtp` directly. It renders one of seven typed templates, sends it through the transport chosen at start-up from `HEARTHKEY_SMTP_*`, and reports only whether a message really left through SMTP — `false` on the log transport and `false` on any failure — so a mail problem never fails the request that caused it. There is no queue and no retry (see the comment in `mailer.go`); a send happens once, inside the request or just after it, and a caller that gets back `false` still has the link it already built to show or send by hand.

| Variable | Meaning |
| --- | --- |
| `HEARTHKEY_SMTP_HOST` | Relay hostname. Unset means messages are written to the server log, body included, and `GET /api/v1/status` reports `"mail": "log"`, `"mailConfigured": false` |
| `HEARTHKEY_SMTP_PORT` | Default 587 |
| `HEARTHKEY_SMTP_TLS` | `starttls` (default; the relay must offer it, there is no downgrade), `tls` for an implicit-TLS port such as 465, or `none` for a relay on localhost or a private network |
| `HEARTHKEY_SMTP_FROM` | Required with a host: `hearthkey@example.com` or `Hearthkey <hearthkey@example.com>` |
| `HEARTHKEY_SMTP_USERNAME`, `HEARTHKEY_SMTP_PASSWORD` | PLAIN authentication when set; `HEARTHKEY_SMTP_PASSWORD_FILE` reads the password from a Docker or systemd secret |
| `HEARTHKEY_PUBLIC_URL` | Where a mailed or displayed link points: absolute, `http` or `https`, no query or fragment. Optional with no SMTP host; required once one is set (the server refuses to start otherwise, naming the missing setting). `GET /api/v1/status` reports it as `publicUrl` (`""` when unset). It is also what passkeys are bound to: its host is the relying-party id, so **changing this hostname orphans every registered passkey** and the people holding them sign in with their authenticator app or a recovery code instead. Passkeys are offered only when it is `https`, or `http` on `localhost` |

Every link a message or a page carries comes from `mail.Links`, built once from `HEARTHKEY_PUBLIC_URL`; it takes only a token and never reads a request, so a forged `Host` header cannot influence one. The seven templates (`internal/mail/templates.go`), plain text and English: `invitation`, `password_reset` and `email_confirm` each carry exactly one such link and an expiry; `password_changed`, `email_change_requested`, `email_changed` and `mfa_reset` are notices and never carry one. `hearthkey-server -send-test-mail you@example.com` sends an eighth, `test`, template through the same `Mailer` and exits, which is the way to check a relay before it matters. In development, `docker compose --profile mail up -d` starts Mailpit: SMTP on `localhost:1025` with `HEARTHKEY_SMTP_TLS=none`, inbox at <http://localhost:8025>.

Every attempt that reaches the SMTP transport records `mail.sent` or `mail.failed` through the audit sink, naming the template and the recipient's user id when the caller supplied one, never the address; the log transport (no SMTP host) records neither. Every attempt, on any transport, counts by template and outcome (`sent`, `failed`, `not_configured`) in `hearthkey_mail_attempts_total` (see Metrics).

## Metrics

Set `HEARTHKEY_METRICS_ADDR` (for example `:9464`) and the server serves Prometheus text on `/metrics` of that listener and nowhere else; the API port never exposes it, so the metrics address can stay internal while the API is public. Unset, nothing is collected. The instruments go through the OpenTelemetry SDK with its Prometheus exporter, so an OTLP exporter to a collector is a configuration change later, not a second instrumentation.

| Metric | Labels | What |
| --- | --- | --- |
| `http_server_request_duration_seconds` (histogram) | `http_request_method`, `http_route`, `http_response_status_code` | Time to serve each request. The route is the chi template (`/api/v1/projects/{project}/environments/{env}/secrets/*`, `/api/v1/identities/{id}`), so no project, environment, key name or id appears; requests that matched no route have no route label |
| `hearthkey_db_pool_connections` | `state` = idle, acquired, constructing | pgx pool state; `hearthkey_db_pool_max_connections` is the limit |
| `hearthkey_db_pool_acquires_total`, `hearthkey_db_pool_empty_acquires_total`, `hearthkey_db_pool_acquire_wait_seconds_total` | | Pool pressure |
| `hearthkey_identities` | | Machine identities |
| `hearthkey_tokens` | `principal_type` = user, identity | Live (unexpired, unrevoked) tokens |
| `hearthkey_projects` | | Projects that are not deleted |
| `hearthkey_environments` | | Environments that are not deleted, across every live project |
| `hearthkey_folders` | | Folders that are not deleted, across every live project; each project's root is one of them |
| `hearthkey_groups` | | Groups: named sets of users and identities that join projects as one |
| `hearthkey_custom_roles` | | Roles projects wrote themselves, across every live project; the built-in ones are code and are not counted |
| `hearthkey_organizations_total` | | Organizations that are not deleted |
| `hearthkey_users` | `status` = invited, active, disabled | People on this instance; every status is reported, with zero where nobody is in it |
| `hearthkey_permission_decisions_total` | `subject`, `action` (internal/authz's tables), `outcome` = allowed, denied | The flat permission questions the routes ask, one per question; the rules compiled into a query are counted by the request that carried them |
| `hearthkey_permission_resolution_duration_seconds` (histogram) | `organization` = true, false | Time to resolve one caller's rules in one project, which is what would say whether the cache left out here is ever needed; the label says whether the project had an organization, whose door is asked beside the resolution |
| `hearthkey_mail_attempts_total` | `template`, `outcome` = sent, failed, not_configured | `mail.Mailer` send attempts |
| `hearthkey_photo_uploads_total` | `outcome` = stored, or the `photo_*` code that refused it | Profile photo uploads |
| `hearthkey_mfa_attempts_total` | `method` = otp, recovery, passkey; `outcome` = accepted, or the code that refused it | Second-step sign-in attempts, the passkey-first sign-in included |
| `hearthkey_invitations_total` | `outcome` = issued, resent, accepted, invalid | Invitation links: made, replaced, taken up, or presented after they stopped resolving |
| `hearthkey_license_check_ins_total` | `outcome` = ok, invalid, bound_elsewhere, revoked, unreachable, lease_refused | Licence check-ins: at start, daily, and on demand from the licence page; none on an instance with no key |
| `hearthkey_license_lease_valid_until_seconds` | | When the stored licence lease stops being valid, in Unix seconds; zero with no lease. The grace period runs thirty days past the earlier of this and the subscription's end |
| `hearthkey_reset_links_total` | `outcome` = issued, requested, used, invalid | Password reset links. `requested` is `POST /auth/password/forgot`, counted whoever was asked about, because that route does not know either |
| `go_*`, `process_*` | | The standard Go and process collectors |

No label ever carries a key name, a path, or an actor id; the method label is bounded to the standard methods.

For development, `docker compose --profile metrics up -d` starts Prometheus (<http://localhost:9090>) scraping `host.docker.internal:9464` and Grafana (<http://localhost:3000>, anonymous admin, no login) provisioned with the dashboard in `deploy/metrics/grafana/hearthkey.json`: request rate and latency by route, status codes, pool state, the counts of identities, tokens, projects, environments, folders, groups, custom roles, organizations and people by status, the rates of photo uploads, mail attempts, second steps, invitation and reset links, and permission decisions with their resolution time, and the licence's check-ins and the days its lease has left. Every metric in the table above has a panel, and a test in `internal/metrics` holds the package, the table and this file together. Run the server with `HEARTHKEY_METRICS_ADDR=:9464`. On a rack, import the same JSON into your Grafana and point your Prometheus at the metrics address; `deploy/metrics/prometheus.yml` is the scrape job.

## Telemetry

Off by default: `HEARTHKEY_TELEMETRY=off` is the default and the server then makes no outbound request of its own (its only connections are to PostgreSQL, when configured the SMTP relay, and once a licence key is set the licence check-in described under Licence). There is no receiver yet, so the only other mode is `log`, which writes the payload that a future opt-in reporter would send. The one event is a version ping at start-up:

```json
{"event": "version_ping", "version": "0.1.0", "os": "linux", "arch": "arm64"}
```

That is the whole payload: the build version and the Go runtime's operating system and architecture. No hostname, address, install id, counts or key names. A new field or event means a change to this section.

## Releasing

Push a tag like `v0.1.0`. The release workflow on Gitea downloads the pinned UI, runs the tests, publishes binaries for Linux and macOS with goreleaser to a Gitea release, and pushes a multi-arch image to `src.rnda.dev/hearthkey/hearthkey-backend` tagged with the version, `major.minor`, and `latest`. It needs two org secrets, `CI_USER` and `CI_TOKEN`: a personal access token with `read:repository` (to fetch the frontend release while that repo is private) and `write:package` (to push the image). Gitea's job token cannot do either, and is used only to create the release. Locally, `GITEA_TOKEN=... make ui` fetches the UI the same way.

Every push to `main` also publishes a development image tagged `dev` and `sha-<commit>`. It bundles the frontend's newest `main` build, which the frontend's CI publishes as the generic package `hearthkey-frontend` version `dev`; `GITEA_TOKEN=... make ui-dev` fetches the same build locally. A newer UI reaches the dev image on the next backend push, or by running this workflow by hand. `latest` is written only by tagged releases.

## Deploy

`deploy/` is the reference install: one compose file with Caddy for TLS, the server, and PostgreSQL. The server listens on 8080 on the compose network only and needs no path-based routing in front of it. On the host:

```sh
mkdir -p /opt/hearthkey && cd /opt/hearthkey
# copy deploy/compose.yml, deploy/Caddyfile and deploy/.env.example here
cp .env.example .env && chmod 0600 .env
openssl rand -base64 32            # paste as ROOT_ENCRYPTION_KEY in .env; set DB_PASSWORD and HEARTHKEY_HOST too
docker login src.rnda.dev          # the images are private: a token with read:package
docker compose up -d
docker compose logs hearthkey      # ends with "hearthkey-server listening"
```

Open `https://<HEARTHKEY_HOST>`: with no user yet, the setup page creates the admin account. Caddy issues the certificate from its own CA (`tls internal` in the Caddyfile), so install that CA's root on the machines that must trust it, or remove the line for a public hostname and Caddy uses Let's Encrypt.

A hostname that resolves and a certificate that is already issued mean the setup page is reachable before you open it. Where that matters, set `HEARTHKEY_REQUIRE_SETUP_TOKEN=true` in `.env` before the first start, and the page asks for a token as well (see People). It is in the start-up log the command above already tails, and `docker compose exec hearthkey /hearthkey-server -setup-token` prints it again.

The root key is the whole system. In `.env` it is `ROOT_ENCRYPTION_KEY`; compose turns that into the Docker secret `/run/secrets/root_key`, a root-owned read-only file inside the container that the non-root server reads through `HEARTHKEY_ROOT_ENCRYPTION_KEY_FILE`. It is not in the container's environment and does not appear in `docker inspect`. Compose cannot do the same with a file-backed secret, because the host file's owner and mode carry into the container and a 0600 key is then unreadable by the server's uid.

Upgrade with `docker compose pull && docker compose up -d`; migrations run at start.

### Separate hosts

The web UI and the API can run on different machines, with one rule: the browser must see them as one origin, because the session cookie is `SameSite=Strict` and is never sent cross-site. Give the deployment one public hostname and let the proxy split the paths. With Caddy in front of both:

```
hearthkey.example {
	handle /api/* {
		reverse_proxy api-host:8080
	}
	handle /healthz /readyz {
		reverse_proxy api-host:8080
	}
	handle {
		reverse_proxy web-host:80    # or: root * /srv/hearthkey-ui, file_server, try_files {path} /index.html
	}
}
```

Caddy passes `Host`, `X-Forwarded-Host`, `X-Forwarded-Proto` and `X-Forwarded-For` by default. With nginx, set them yourself; the server needs `X-Forwarded-Proto` to issue the `__Host-` cookie, `Host` or `X-Forwarded-Host` for the same-site check, and `X-Forwarded-For` to tell clients apart for the login failure limits:

```nginx
location /api/ {
    proxy_pass         http://api-host:8080;
    proxy_set_header   Host              $host;
    proxy_set_header   X-Forwarded-Host  $host;
    proxy_set_header   X-Forwarded-Proto $scheme;
    proxy_set_header   X-Forwarded-For   $proxy_add_x_forwarded_for;
}
```

Then tell the server which peers to believe: `HEARTHKEY_TRUSTED_PROXIES` is a comma-separated list of addresses or CIDR ranges, or the word `private` for loopback, link-local, RFC 1918 and ULA ranges, which fits a proxy on the same host or Docker network (the compose file sets it). The client address is taken from the nearest `X-Forwarded-For` entry that a trusted proxy did not itself add, so a client cannot choose its own address by writing the header. Unset, the header is ignored and every request behind the proxy counts as the proxy's address, so the address budget then applies to all of them together; set it whenever a proxy is in front.

Whichever server hands out the UI files needs the single-page fallback (`try_files $uri /index.html`) and nothing else; it never sees the API. Set `HEARTHKEY_WEB_URL=https://hearthkey.example` on the API so the CLI's browser links point at the public name. Two separate hostnames, `ui.example` and `api.example`, are not supported: that would need `SameSite=None` cookies and CORS with credentials, which reopens what the cookie closes.

## Backup and restore

A backup is two things: the database dump and the root key. Either one alone is useless. Keep them in different places.

**What a sealed value is bound to.** Every version of a secret is sealed with the bytes `hk:v2:<secret id>:<version>` as associated data, so the ciphertext belongs to that row and that version of it and to nothing else. A blob copied onto another secret, onto another version of the same secret, or into another environment's row does not open, and an incomplete dump cannot be patched up by moving ciphertext between rows. The binding is not the address, which is why renaming or moving a folder, and moving a secret between folders, rewrite paths only and touch no ciphertext. A restore therefore needs the whole `secrets` and `secret_versions` pair as it was dumped, with the ids intact; restoring `secret_versions` under freshly generated secret ids would leave every value unreadable.

```sh
cd /opt/hearthkey
docker compose exec -T postgres pg_dump -U hearthkey --clean --if-exists hearthkey | gzip > hearthkey-$(date +%F).sql.gz
cp .env hearthkey-$(date +%F).env   # the root key (and the database password)
```

Restore onto a fresh host: put `compose.yml`, `Caddyfile` and the backed-up `.env` in place, load the dump into the database, then start the rest.

```sh
docker compose up -d postgres
gunzip -c hearthkey-YYYY-MM-DD.sql.gz | docker compose exec -T postgres psql -U hearthkey -d hearthkey -q >/dev/null
docker compose up -d
docker compose logs hearthkey | tail
```

The dump was taken with `--clean`, so loading it also works on a database the server has already migrated. Confirm the restore with `curl -sk https://<host>/api/v1/status`, which reports the active `dataKeyVersion`, then read one secret through the CLI or the UI; that is the proof the values decrypt.

If the `.env` on the new host carries a different root key, the server refuses to start and the log says so:

```
root key does not unwrap the stored data key (version 1): HEARTHKEY_ROOT_ENCRYPTION_KEY is not the key this database was encrypted with; check that the database and the root key come from the same install or backup
```

That message means the database and the key come from different installs. No secret has been touched; fix the key and start again.

### When nobody can sign in

An administrator who has forgotten their password, on an install with no mail, still has the server binary. It works directly on the database, where the connection string and the root key already are, so it needs nobody to be signed in:

```sh
docker compose exec hearthkey /hearthkey-server -reset-link erik@example.com
```

```
Password reset link for erik@example.com, valid for 1 hour, usable once:

https://hearthkey.lan/reset-password/hkr_T3n8…w0Pz

All of this user's sessions have been revoked. Two-step verification, if set up, still applies.
```

If they have lost their second factor instead, `-reset-mfa` is the counterpart:

```sh
docker compose exec hearthkey /hearthkey-server -reset-mfa erik@example.com
```

```
Two-step verification has been reset for erik@example.com:
the authenticator, every passkey and the recovery codes are gone.

All of this user's sessions have been revoked. They sign in with their password,
and are asked to set a second step up again if this instance requires one.
```

It prints no credential, because there is none to print: the password still works, and where `requireMfa` applies the next sign-in asks for a new factor to be set up. It records `user.mfa_reset` with `server-cli` as the actor and mails the same notice the administrator's route sends.

`-reset-link` prints the link on standard output (the log goes to standard error), revokes that user's sessions, records the issue with `server-cli` as the actor, and exits without listening. With no `HEARTHKEY_PUBLIC_URL` the link is a path rather than an address, to be opened on whatever host you reach Hearthkey at. This belongs to the server rather than to `hk`, which is a static API client with no database in it.

## Conventions

- Configuration comes only from `HEARTHKEY_*` environment variables (see `.env.example`).
- Every request logs one line (`msg=request`) with method, path, status, size, duration, remote address and request id, plus `actor_type` and `actor_id` when the caller authenticated, `project` and `env` once the path resolved to them, and `folder` and `key` on folder and secret routes, so reads are attributable as well as writes. The logged path is scrubbed first: a single-use link is a page of the web UI, so `GET /invite/hki_…` arrives here whole, and anything after `hki_`, `hkr_`, `hke_` or `hkm_` is cut from the path and from a logged error string. Secret writes additionally produce an `msg=audit` line through the audit sink, as do the account lifecycle (including `user.mfa_reset`, naming the person by id), the instance settings (`instance.setting_updated`, naming the setting in `key`), the instance privileges (`instance.privilege_granted`, `instance.privilege_revoked`, each naming the holder and the grant by id, never an address), the groups (`group.created`, `group.updated`, `group.deleted`, `group.member_added`, `group.member_removed`, naming the group by id and, on the two member events, the principal whose access changed), the machine identities (`identity.created`, `identity.updated`, `identity.secret_rotated`, `identity.deleted`, naming the identity by id and the organization that owns it, never the client secret), a project's roles (`role.created`, `role.updated`, `role.deleted`, each naming the slug and carrying `doc_before` and `doc_after`, short hashes of the permission document rather than the rules themselves; `role.hidden` and `role.shown` for a built-in role taken out of the pickers and put back) and the additional privileges (`privilege.granted`, `privilege.revoked`, naming the principal whose access changed, the grant by id and its slug). No log line ever carries a secret value.
- Every API error is `{"error": {"code": "...", "message": "..."}}`, including 404 and 405. `code` names the exact failure and is stable forever; `message` is a fixed English sentence for developers and logs, the same on every occurrence and never carrying user data; the category is the HTTP status. An optional `params` object carries the scalars behind the sentence so a client can word it in its own language: it is absent unless the code below lists one, and keys may be added to it, so read it defensively. Two codes carry a list instead: `key_acknowledgement_required`, the findings the caller is asked to acknowledge, each shaped like an error body, and `step_up_required`, the ways the session may re-prove itself.

| Status | Code | Message | Params |
| --- | --- | --- | --- |
| 400 | `body_too_large` | request body exceeds the size limit | `max` |
| 400 | `body_empty` | request body is empty |  |
| 400 | `body_malformed` | request body is not valid JSON |  |
| 400 | `body_not_single_object` | request body must be a single JSON object |  |
| 400 | `path_invalid` | the path is not valid percent-encoding |  |
| 400 | `key_empty` | key must not be empty |  |
| 400 | `key_too_long` | key must be at most 256 characters | `max` |
| 400 | `key_not_text` | key must be valid UTF-8 without NUL |  |
| 400 | `key_wildcard` | key must not contain *, the glob wildcard |  |
| 400 | `key_slash` | key must not contain /, which separates a key from its folder |  |
| 400 | `key_control_chars` | key must not contain control characters | `found`, the offending characters |
| 400 | `key_shell_chars` | key must not contain shell metacharacters (= ; & \| < > ( ) { } [ ] $ ` \ ! # ~ ? ^) | `found` |
| 400 | `key_quotes` | key must not contain quotes | `found` |
| 400 | `key_whitespace` | key must not contain spaces or tabs | `found` |
| 400 | `key_punctuation` | key must not contain @ + , or % | `found` |
| 400 | `key_colon` | key must not contain a colon | `found` |
| 400 | `key_non_ascii` | key must contain only ASCII characters | `found` |
| 400 | `key_structure` | a key or folder name must not be empty or start with . or - |  |
| 400 | `key_not_uppercase` | the last segment of the key must be uppercase | `found`, the lowercase letters |
| 400 | `key_acknowledgement_required` | the key was flagged by checks set to warn; repeat the write with acknowledgeWarnings true to save it anyway | `warnings`, the only list-valued param: the findings, each `{code, message, params}` like an error body |
| 400 | `value_required` | value is required |  |
| 400 | `value_too_large` | value must be at most 65536 bytes | `max` |
| 400 | `value_not_utf8` | value must be valid UTF-8 |  |
| 400 | `version_invalid` | version must be a positive integer |  |
| 400 | `identity_name_empty` | identity name must not be empty |  |
| 400 | `identity_name_too_long` | identity name must be at most 64 characters | `max` |
| 400 | `identity_name_invalid` | identity name must be printable text |  |
| 400 | `first_name_empty` | first name must not be empty |  |
| 400 | `first_name_too_long` | first name must be at most 64 characters | `max` |
| 400 | `first_name_invalid` | first name must be printable text |  |
| 400 | `last_name_empty` | last name must not be empty |  |
| 400 | `last_name_too_long` | last name must be at most 64 characters | `max` |
| 400 | `last_name_invalid` | last name must be printable text |  |
| 400 | `display_name_too_long` | display name must be at most 64 characters | `max` |
| 400 | `display_name_invalid` | display name must be printable text |  |
| 400 | `locale_invalid` | locale must be a language tag such as en or pt-BR |  |
| 400 | `slug_invalid` | a slug is 1 to 64 lowercase letters, digits and hyphens, must not start or end with a hyphen, and must not be a UUID |  |
| 400 | `name_empty` | name must not be empty |  |
| 400 | `name_too_long` | name must be at most 64 characters | `max` |
| 400 | `name_invalid` | name must be printable text |  |
| 400 | `description_too_long` | description must be at most 256 characters | `max` |
| 400 | `permissions_invalid` | the permissions document is not valid | `index`, the rule at fault, absent when the document itself is not a list of rules; `reason`, what is wrong with it |
| 400 | `role_slug_reserved` | that role slug is reserved |  |
| 400 | `role_cannot_be_hidden` | the admin role cannot be hidden |  |
| 400 | `nothing_to_change` | the request names no field to change |  |
| 400 | `temporary_range_invalid` | a temporary range is a whole number followed by s, m, h, d or w, such as 4h or 7d |  |
| 400 | `field_not_supported` | this field is not supported by this server yet | `field`, the one that was named |
| 400 | `email_invalid` | invalid email address |  |
| 400 | `invitation_invalid` | this invitation link is no longer valid |  |
| 400 | `reset_token_invalid` | this password reset link is no longer valid |  |
| 400 | `email_change_invalid` | this email change link is no longer valid |  |
| 400 | `mfa_token_invalid` | this sign-in is no longer valid; start again from the password |  |
| 400 | `mfa_code_invalid` | that code is not correct | `attemptsLeft`, how many the challenge has left, on the second step of a sign-in |
| 400 | `recovery_code_invalid` | that recovery code is not correct | `attemptsLeft`, as above |
| 400 | `passkey_registration_failed` | that passkey could not be registered |  |
| 400 | `passkey_assertion_failed` | that passkey could not be verified |  |
| 400 | `password_weak` | password must be 8 to 1024 characters | `min`, `max` |
| 400 | `user_code_mismatch` | the code does not match this login request |  |
| 400 | `confirmation_mismatch` | the confirmation does not match |  |
| 400 | `too_many_environments` | a project may have at most 50 environments | `max` |
| 400 | `limit_invalid` | limit must be a whole number between 1 and 1000 | `max` |
| 400 | `cursor_invalid` | the cursor is not one this server issued |  |
| 400 | `too_many_paths` | at most 32 paths per export | `max` |
| 400 | `path_too_long` | a path must be at most 1024 characters | `max` |
| 400 | `folder_too_deep` | a folder must be at most 32 levels below the root | `max` |
| 400 | `setting_invalid` | that is not a valid value for this setting | `setting`, which one the value was for |
| 400 | `photo_type_unsupported` | a photo must be a JPEG, PNG or WebP image |  |
| 400 | `photo_dimensions_too_large` | a photo must be at most 8192 pixels on a side | `max` |
| 400 | `photo_unreadable` | the image could not be decoded |  |
| 400 | `license_invalid` | the licence key was not accepted |  |
| 400 | `principal_out_of_scope` | that would reach outside the scope it belongs to | `users`, `identities`, `groups`, the counts of the organization's own principals that are direct members, on a project move out of an organization; `members`, the count of its organization's own principals, on a group transferred out to the instance; none otherwise (a principal an organization owns given anything outside it, an instance-level group given one of them, anything moved straight from one organization to another) |
| 400 | `policy_exceeds_instance` | an organization may not allow longer than the instance does | `setting`, `max` (the instance's ceiling, in seconds) |
| 400 | `guardrail_allows` | every rule of a guardrail must forbid | `index` (the rule) |
| 401 | `unauthorized` | a bearer token or session cookie is required, or the one given is invalid, expired or revoked |  |
| 401 | `invalid_credentials` | the credentials are incorrect |  |
| 401 | `current_password_incorrect` | current password is incorrect |  |
| 401 | `account_disabled` | this account is disabled |  |
| 401 | `setup_token_invalid` | the setup token is missing or incorrect |  |
| 403 | `cross_site_request` | cross-site request rejected |  |
| 403 | `user_session_required` | this action requires a user session |  |
| 403 | `permission_denied` | you do not have permission to do this | `subject` and `action`, what was refused |
| 403 | `step_up_required` | this change needs your password again | `methods`, the list of ways to re-prove the session; `totpRequired`, whether a code goes with the password |
| 403 | `mfa_required_by_organization` | this organization requires two-step verification | `organizationId`, `organizationSlug`, `organizationName` |
| 403 | `organization_session_expired` | this organization requires a newer sign-in | `organizationId`, `organizationSlug`, `organizationName` |
| 403 | `organization_token_expired` | this organization requires a newer machine token | `organizationId`, `organizationSlug`, `organizationName` |
| 403 | `license_required` | this needs a Hearthkey licence in force | `feature` (`organizations`) on an organization write |
| 404 | `project_not_found` | no such project |  |
| 404 | `organization_not_found` | no such organization |  |
| 404 | `guardrail_not_found` | no such guardrail |  |
| 404 | `environment_not_found` | no such environment |  |
| 404 | `secret_not_found` | no such secret | `key`, on a move that names a key the source folder does not hold |
| 404 | `folder_not_found` | no such folder | `path`, the first level of the address that does not exist, on a write that did not ask to create it |
| 409 | `secret_exists` | a secret with that key is already there | `path` and `key`, the destination of a move or the address of an add, and the name already there; `key` is absent when a concurrent write took the name |
| 409 | `folder_exists` | a folder with that name is already there |  |
| 409 | `folder_not_empty` | the folder is not empty; repeat the request with recursive to delete what is in it |  |
| 409 | `folder_is_root` | the root folder cannot be renamed or moved |  |
| 409 | `folder_move_into_self` | a folder cannot be moved into itself or into a folder inside it |  |
| 404 | `identity_not_found` | no such identity |  |
| 404 | `user_not_found` | no such user |  |
| 404 | `photo_not_found` | no such photo |  |
| 404 | `role_not_found` | no such role |  |
| 404 | `membership_not_found` | no such membership |  |
| 404 | `privilege_not_found` | no such privilege |  |
| 404 | `group_not_found` | no such group |  |
| 404 | `group_member_not_found` | no such group member |  |
| 404 | `session_not_found` | no such session |  |
| 404 | `passkey_not_found` | no such passkey |  |
| 404 | `instance_privilege_not_found` | no such instance privilege |  |
| 404 | `login_request_not_found` | no such login request |  |
| 404 | `login_request_expired` | the login request has expired |  |
| 404 | `route_not_found` | no such route |  |
| 405 | `method_not_allowed` | method not allowed |  |
| 405 | `versions_read_only` | versions are read-only |  |
| 409 | `project_slug_taken` | a project with that slug already exists |  |
| 409 | `environment_slug_taken` | an environment with that slug already exists in this project |  |
| 409 | `environment_slug_in_use` | roles or privileges in this project name that environment slug | `roles` and `privileges`, how many of the project's own would change meaning; `organizationRoles`, `organizationPrivileges` and `guardrails`, how many of its organization's |
| 409 | `role_slug_taken` | a role with that slug already exists in this project |  |
| 409 | `role_in_use` | that role is still assigned | `count`, how many assignments name it |
| 409 | `role_hidden` | that role is hidden | `role`, the slug |
| 409 | `privilege_exists` | that membership already has a privilege with that slug |  |
| 409 | `identity_name_taken` | an identity with that name already exists |  |
| 409 | `email_taken` | a user with that email address already exists |  |
| 409 | `membership_exists` | that principal is already a member of this project |  |
| 409 | `membership_inherited` | that membership belongs to the project's organization; change it there | `organizationId`, `organizationSlug`, `organizationName` |
| 409 | `group_slug_taken` | a group with that slug already exists |  |
| 409 | `group_member_exists` | that principal is already in this group |  |
| 409 | `group_read_only` | this group is managed by a directory and cannot be changed here |  |
| 409 | `last_admin` | there must be one active administrator left |  |
| 409 | `cannot_modify_self` | you cannot do this to your own account |  |
| 409 | `user_status_invalid` | this action does not apply to a user in that state | `status`, the one they are in |
| 409 | `setup_complete` | setup has already been completed |  |
| 409 | `already_decided` | this login request has already been decided |  |
| 409 | `mail_not_configured` | this server cannot send mail, so an address cannot be confirmed |  |
| 409 | `totp_already_enabled` | an authenticator app is already set up |  |
| 409 | `totp_not_pending` | no authenticator app is waiting to be confirmed |  |
| 409 | `mfa_method_unavailable` | that second step is not available on this account |  |
| 409 | `mfa_required_by_policy` | a two-step requirement applies to this account, so the last factor cannot be removed |  |
| 409 | `passkeys_unavailable` | this server cannot use passkeys; it needs a public URL over HTTPS |  |
| 409 | `license_bound_elsewhere` | the licence key is bound to another instance |  |
| 409 | `license_read_only` | the licence key is set by the server's environment |  |
| 409 | `organization_slug_taken` | an organization with that slug already exists |  |
| 409 | `guardrail_slug_taken` | a guardrail with that slug already exists in this organization |  |
| 409 | `organization_not_empty` | the organization still owns projects, people, identities or groups | `projects`, `users`, `identities`, `groups` (counts) |
| 409 | `external_members_not_allowed` | this organization does not allow members from outside it | `organizationId`, `organizationSlug`, `organizationName` |
| 409 | `principal_has_outside_access` | the principal still has access outside that organization | `memberships`, `privileges`, `groups` (counts), `instanceAdmin` (whether they hold the instance's admin role); `members` (count) on a group |
| 413 | `photo_too_large` | a photo must be at most 5242880 bytes | `max` |
| 429 | `rate_limited` | too many attempts; retry later | `retryAfter`, in whole seconds, the same number as the `Retry-After` header |
| 502 | `license_service_unreachable` | the licence service could not be reached or gave no usable answer |  |
| 503 | `unavailable` | the server is temporarily unavailable | `reason`: `database` or `keys` |
| 500 | `internal_error` | internal server error |  |

- Migrations are `internal/db/migrations/NNNNN_name.sql` with `-- +goose Up` / `-- +goose Down` sections, embedded in the binary and tracked in a `hearthkey_migrations` table. They run on startup unless `HEARTHKEY_AUTO_MIGRATE=false`.
- Encrypted values are AES-256-GCM blobs laid out as nonce ‖ ciphertext ‖ tag. `internal/crypto` has known-answer tests; changes there need line-by-line review.
- Key hierarchy: the root key (`HEARTHKEY_ROOT_ENCRYPTION_KEY`, or `_FILE` for Docker and systemd secrets) wraps a data key generated on first start and stored in `kms_keys`. Secret values are sealed under the data key with the secret's id and version as associated data (see Backup and restore). **A database backup is useless without the root key**; see Backup and restore. The server refuses to start, with a message naming the setting, if the root key does not unwrap the stored data key, and `GET /api/v1/status` reports the active data key version.
