import js from '@eslint/js';
import globals from 'globals';
import react from 'eslint-plugin-react';
import reactHooks from 'eslint-plugin-react-hooks';
import reactRefresh from 'eslint-plugin-react-refresh';
import tseslint from 'typescript-eslint';
import { defineConfig, globalIgnores } from 'eslint/config';
import noPhysicalDirection from './eslint/no-physical-direction.js';
import separateTypeSpecifiers from './eslint/separate-type-specifiers.js';

const hearthkey = {
  rules: {
    'no-physical-direction': noPhysicalDirection,
    'separate-type-specifiers': separateTypeSpecifiers,
  },
};

export default defineConfig([
  globalIgnores(['dist', '.pnpm-store', 'src/routeTree.gen.ts', 'src/paraglide', 'vendor']),
  {
    files: ['**/*.{ts,tsx}'],
    extends: [
      js.configs.recommended,
      tseslint.configs.recommended,
      reactHooks.configs.flat.recommended,
      reactRefresh.configs.vite,
    ],
    languageOptions: {
      ecmaVersion: 2022,
      globals: globals.browser,
    },
    // Types come in and go out through their own `import type { … }` and
    // `export type { … }`, never an inline `type` qualifier beside the values.
    plugins: { hearthkey },
    rules: { 'hearthkey/separate-type-specifiers': 'error' },
  },
  {
    // TanStack file routes export the Route object next to its component, and
    // library components export their CVA variants and small helpers beside them,
    // and a story exports its name and description beside its component.
    files: [
      'src/routes/**/*.tsx',
      'src/components/**/*.tsx',
      'src/stories/**/*.tsx',
      'src/ee/**/*.tsx',
    ],
    rules: { 'react-refresh/only-export-components': 'off' },
  },
  {
    // Logical layout utilities only: a page written in start and end reads
    // correctly in both directions with no second stylesheet.
    files: ['src/**/*.{ts,tsx}'],
    plugins: { hearthkey },
    rules: { 'hearthkey/no-physical-direction': 'error' },
  },
  {
    // Every word a person reads comes from the catalogue: a literal in a page
    // or a library component is a string that will never be translated. Tests
    // assert on English on purpose, and the stories gallery is chrome for the
    // people building the UI, so neither is covered. allowedStrings holds
    // punctuation, the internal enum values that reach JSX through a
    // comparison, and the ASCII examples that are deliberately untranslated.
    // An escape is a per-line disable with a reason; there should be very few.
    files: ['src/routes/**/*.tsx', 'src/components/**/*.tsx', 'src/ee/**/*.tsx'],
    ignores: ['**/*.test.tsx', 'src/stories/**', 'src/ee/stories/**'],
    plugins: { react },
    rules: {
      'react/jsx-no-literals': [
        'error',
        {
          noStrings: true,
          // The rule's prop check is all-or-nothing: turning it on reports
          // every className, variant and autoComplete in the tree (339 of
          // them here) with no way to allow an attribute by name, which
          // would bury the handful of real cases. Prose props (aria-label,
          // placeholder, title, label) are covered instead by the
          // pseudolocale render test per route, which reads them off the
          // rendered DOM.
          ignoreProps: true,
          allowedStrings: [
            '·',
            '…',
            '/',
            'Hearthkey',
            'jellyfin',
            'jellyfin/DB_PASSWORD',
            'credentials',
            'created',
            'delete',
            'edit',
            'everywhere',
            'new',
            'password',
            'rotate',
            'rotated',
            'status',
          ],
        },
      ],
    },
  },
]);
