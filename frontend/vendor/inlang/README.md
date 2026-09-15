# Vendored inlang plugins

The two plugins `project.inlang/settings.json` names, copied from their npm
tarballs so that `pnpm install`, `pnpm test` and `pnpm build` never fetch and
run code from a CDN. The inlang SDK reads a non-http `modules` entry from disk,
resolved from the repository root, and executes it exactly as it would a
fetched one. Both are MIT (Opral US Inc.), licence alongside.

| File | Package | Tarball integrity |
| --- | --- | --- |
| `plugin-message-format-4.4.0.js` | `@inlang/plugin-message-format@4.4.0`, `dist/index.js` | `sha512-n4aXt6XVg5kxhKoLAhi9nMgZtCA9iS0QOaXte56VqxWHcfj9O4c4gOkyVQZH7H9D8h7OZufCrO1sZGYOypPwEA==` |
| `plugin-m-function-matcher-2.2.6.js` | `@inlang/plugin-m-function-matcher@2.2.6`, `dist/index.js` | `sha512-sEDVWjY8WgDq0mkEy117IZwYuzZHUZsnCV0IiRfheAW03mbnWAK/eOlECjxncKxWdQOpT0QI7rebvZRZFu4t8w==` |

To update one: `npm pack @inlang/<name>@<version>`, check the printed
integrity against the registry's (`npm view @inlang/<name>@<version> dist.integrity`),
copy `package/dist/index.js` here under the new version, point
`project.inlang/settings.json` at it and update this table. Nothing formats or
lints these files.
