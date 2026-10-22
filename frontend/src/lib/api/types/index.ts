/**
 * Every shape the server sends or takes, one file per area of the API. The
 * area files beside this folder hold only the calls; `@/lib/api` re-exports
 * both, so a caller imports a type from there.
 *
 * Naming: an answer is a bare noun (`Project`, `PermissionCheck`), a body
 * sent to the server is `…Request`, and what a list route narrows by is
 * `…Filters`. A shape two areas share lives in `refs.ts`, and a union of
 * words the server uses in more than one shape in `enums.ts`.
 */
export * from './enums';
export * from './refs';
export * from './organizations';
export * from './license';
export * from './errors';
export * from './rules';
export * from './paging';
export * from './status';
export * from './auth';
export * from './account';
export * from './mfa';
export * from './invitations';
export * from './projects';
export * from './folders';
export * from './secrets';
export * from './identities';
export * from './overview';
export * from './access';
export * from './roles';
export * from './users';
export * from './groups';
export * from './instance';
