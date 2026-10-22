# hearthkey/hearthkey: frontend/

Web UI for Hearthkey, a self-hosted secrets manager. React 19, Vite 8, TanStack Router (file-based) + TanStack Query, Tailwind v4, Base UI, Paraglide JS, pnpm.

## Commands

- `pnpm dev` (also serves the component gallery at `/stories/`), `pnpm build` (i18n, typecheck, bundle), `pnpm typecheck`, `pnpm lint`, `pnpm format`, `pnpm format:check`, `pnpm test`, `pnpm test:watch`.
- `pnpm i18n` compiles `src/paraglide` and writes the `messages/en-XA.json` pseudolocale; install, `dev` and `build` run it, and its output is generated, never committed.

## Tests

- `src/lib/**/*.test.ts` are node unit tests. Route tests sit beside their page as `src/routes/<page>/<name>.test.tsx`, start with `// @vitest-environment jsdom`, and render the real router against the fake API in `src/test/harness.tsx`: `fakeApi(options)` then `renderApp(api, path)`, asserting on `api.find(method, path)` and `app.location()`; `api.fails(method, path, …)` makes one route answer an error. The defaults are one project `homelab` with `dev`, `staging` and `prod`, signed in as its admin. The fake types every row against `src/lib/api/types`, so it cannot drift.
- A route that reads or rewrites the URL or the history also needs a test through `renderAppInBrowser`, which runs on a browser history: a memory history does not notice a rewrite the router must.
- Query by role and label. A dropdown menu needs `await screen.findByRole('menu')` before its items. Nothing touches the network. Every route renders once under `en-XA` with `expectNoEnglish()` to catch text outside the catalogue. `storedText()` is everything in browser storage, for asserting a secret never reached it. Enterprise tests wrap the open fake with `fakeEnterprise(api, options)` from `src/ee/test/fake.ts`.

## Change together

- A new or changed component: its story under `src/stories/` (`src/stories/README.md`; stories fake anything asynchronous with a timer and never call the API), looked at in right-to-left and in `en-XA`.
- A new server error code: an entry in `src/lib/errorCodes.ts`, which mirrors the backend README's table (a test checks every code has one), and its sentence through `describeError`.
- A new server shape: its type in `src/lib/api/types/` and the harness's fake.

## Rules

- Routes live in `src/routes`, one directory per page mirroring its URL. A page is its directory's `route.tsx`, its test sits beside it, and its own parts go in a `-components/` folder there (the router ignores the `-` prefix); a part another page needs moves to `components/platform`. `src/routeTree.gen.ts` is generated and committed. Project pages sit under the pathless `_project/`, and a `foo_/bar/` directory keeps a page out of `foo`'s layout without changing its URL. A route needs no `errorComponent` or `notFoundComponent` of its own unless it has something to say: the router's defaults are `RouteError` and `RouteNotFound`.
- Fetch through `src/lib/api/`, one file per area of the API holding only calls, `queryOptions`, keys and mutations, all re-exported from `@/lib/api`; a new area is a new file. Every shape lives once in `src/lib/api/types/` (the short shapes one thing names another by in `refs`, shared unions in `enums`), never copied inline. An answer is a bare noun (never `…Response`, `…Result` or `…State`), a body sent is `…Request`, and what a list route narrows by is `…Filters`. Nothing calls `fetch` from a component.
- Data: define `queryOptions`, call `ensureQueryData` in the route `loader` and read with `useSuspenseQuery`. Anything about one project is keyed with `projectKey(project, …)`. A place that needs a whole list reads it through `fetchAll`, never one page.
- Components: `src/components/primitive` is Base UI behaviour with CVA variants and no product knowledge; `src/components/platform` is everything Hearthkey-specific. One folder per component with an `index.ts` barrel, `data-slot` attributes, props spread last and `cn(variants({...}), className)`. Composition is Base UI's `render` prop, never `asChild`. Look in `src/components` before building anything, and add to the library rather than styling raw elements in a page. Platform files import siblings relatively, never through their own barrel. Before writing or changing a primitive, read Base UI's docs: https://base-ui.com/llms.txt, then the pages it links.
- Colours are the semantic tokens in `src/styles.css`; no `dark:` variants or raw palette shades in components.
- Brand assets (`public/brand/*.svg`, `public/favicon.svg`, `src/components/platform/Ember/mark.ts`) come from a generator outside this repository: never hand-edit them; ask a maintainer for a change.
- Text: every word a person reads comes from `messages/en.json` through Paraglide (`m.secrets_title()`; keys named by where the text appears, shared words `common_*`), and `react/jsx-no-literals` refuses a literal. Parameters are named, plurals are variants, and a sentence with inline markup or interpolated data uses `Rich` from `src/lib/i18n.tsx`. Dates go through `src/lib/format.ts`. API errors render from their code through `describeError`, never from the server's message. The inlang plugins are vendored under `vendor/inlang/` and never fetched from a CDN.
- Direction: logical layout utilities only (`ms-`, `pe-`, `start-`, `text-start`, `border-e`), enforced by `hearthkey/no-physical-direction`. Transforms pair with an `rtl:` variant, an icon that points takes `mirrors`, keys, ids, patterns and URLs get `dir="ltr"`, text a person typed gets `dir="auto"`, and a name inside a sentence sits in `<bdi>`.

## Security

- The session is an http-only cookie the server sets; `src/lib/session.ts` keeps only the user, in memory. Never store a token in the browser.
- A one-time value (a secret value, an authenticator secret, recovery codes, a client secret, a single-use link, a sign-in's `mfaToken`) never reaches a query, browser storage, the URL, a history entry or its state: it is a mutation's answer held in component state, the mutation carries `gcTime: 0` and is `reset()` on close. Secret values are fetched only when asked for and never cached.
- A single-use link's `$token` route only captures the token into memory (`holdLinkToken`) and redirects, replacing, to the tokenless page beside it, which reads it with `useLinkToken`. Every reason a link fails shows the same dead-link panel and never says which. A link that only confirms waits for a button press, so a mail scanner cannot spend it. Navigate through the router, never `window.history`.
- `src/lib/can.ts` only hides controls; the server is the authority. A control the caller may not use is absent rather than disabled, except where the server would refuse for a reason worth showing, such as the last administrator.
- A write that needs a recent re-proof is wrapped in `stepUp.run(reason, action)` from `useStepUp()`; a `step_up_required` opens the dialog and runs the action again, once.
- `SecretField` never uses `type="password"`; spread `noAutofill` on any other field password managers should leave alone.
- `localStorage` holds only per-browser conveniences (the last project, the page size), never anything that decides access.

## Pages

- A page that belongs to a project names it in `?project=`, never in the path; `_project/route.tsx` loads it, keeps it on every link and shows the project picker when the address names none or the caller cannot open it.
- A table's state is its address: `cursor`, `search` and each filter by its query name, which the route's `validateSearch` drops when malformed. Tables page on the server through `usePagination` and the `Pagination` primitive, and filters go to the server, never applied to what arrived. Next and Previous push a history entry; typing a search, changing a filter or the page size replaces it and drops `cursor`. Search boxes use `useSearchBox`.
- Destructive steps go through `ConfirmDialog`; edits open in a `Sheet`.

## Enterprise

- `src/ee/` is proprietary (`src/ee/LICENSE`); outside contributions need the contributor licence agreement (`CONTRIBUTING.md`). Open code never imports it: `src/ee/boundary.test.ts` allows only `src/routeTree.gen.ts` and the gallery's `stories/gallery/library.ts`. Its pages are file routes under `src/ee/routes/`, mounted at `/admin` by `src/routes/admin/(ee)/__virtual.ts`, and its calls and shapes are in `src/ee/api/`, never `src/lib/api`.
- A page asks about its feature by name (`features.organizations` on `/status`), never a tier. A licence that is not in force turns growth off (`useLicensedGrowth`), never reading or a way out.
- A page another scope reuses is a platform component taking a scope (`UserAdmin`, `IdentityAdmin`, `GroupList`, `GroupDetail`, `RoleEditor`, `RulesEditor`, `AccessTabs`); enterprise pages import them from `@/components/platform`, never from a route's `-components`.
