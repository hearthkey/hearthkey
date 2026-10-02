# Contributing

Thank you for wanting to help. Issues and pull requests are welcome.

## Before you start

- Read `README.md` for how to run the UI and the tests, and `CLAUDE.md` for the conventions the code follows.
- `pnpm lint`, `pnpm typecheck`, `pnpm test` and `pnpm format:check` must pass.
- Keep commits small, each one building and passing the tests.

## The src/ee/ directory

Everything under `src/ee/` is enterprise code under its own proprietary licence (`src/ee/LICENSE`), not the licence of the rest of this repository. Outside contributions to anything under `src/ee/` are accepted only from someone who has signed the Hearthkey contributor licence agreement; ask for it in an issue before you open a pull request that touches `src/ee/`. Contributions to the rest of the repository need no agreement.

Code outside `src/ee/` never imports anything under `src/ee/`. The enterprise pages import the open code, and `src/routes/admin/(ee)/__virtual.ts` is the one place that registers their routes (the router plugin writes them into `src/routeTree.gen.ts`). The component gallery, which is never built into a release, also lists their stories. A test enforces this.
