import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import reactRefresh from 'eslint-plugin-react-refresh'
import tseslint from 'typescript-eslint'
import { defineConfig, globalIgnores } from 'eslint/config'
import noPhysicalDirection from './eslint/no-physical-direction.js'

export default defineConfig([
  globalIgnores(['dist', '.pnpm-store', 'src/routeTree.gen.ts']),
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
  },
  {
    // TanStack file routes export the Route object next to its component, and
    // library components export their CVA variants and small helpers beside them,
    // and a story exports its name and description beside its component.
    files: ['src/routes/**/*.tsx', 'src/components/**/*.tsx', 'src/stories/**/*.tsx'],
    rules: { 'react-refresh/only-export-components': 'off' },
  },
  {
    // Logical layout utilities only: a page written in start and end reads
    // correctly in both directions with no second stylesheet.
    files: ['src/**/*.{ts,tsx}'],
    plugins: { hearthkey: { rules: { 'no-physical-direction': noPhysicalDirection } } },
    rules: { 'hearthkey/no-physical-direction': 'error' },
  },
])
