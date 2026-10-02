# Contributing

Thank you for wanting to help. Issues and pull requests are welcome.

## Before you start

- Read `README.md` for how to run the server and the tests, and `CLAUDE.md` for the conventions the code follows.
- `make lint` and `make test` must pass; `make test-db` too when your change touches the database.
- Keep commits small, each one building and passing the tests.

## The ee/ directory

Everything under `ee/` is enterprise code under its own proprietary licence (`ee/LICENSE`), not the licence of the rest of this repository. Outside contributions to anything under `ee/` are accepted only from someone who has signed the Hearthkey contributor licence agreement; ask for it in an issue before you open a pull request that touches `ee/`. Contributions to the rest of the repository need no agreement.

Code outside `ee/` never imports anything under `ee/`: the open code defines the interfaces, and `cmd/hearthkey-server` is the one place that wires the enterprise implementations into them. A test enforces this.
