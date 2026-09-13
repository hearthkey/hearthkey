import { execSync } from 'node:child_process'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig, type Plugin } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import { paraglideVitePlugin } from '@inlang/paraglide-js'

const BACKEND = process.env.HEARTHKEY_BACKEND_URL ?? 'http://localhost:8080'

/**
 * The version the server reports for this UI. Releases set HEARTHKEY_UI_VERSION;
 * local builds describe the git checkout so "unknown" never shows up.
 */
function uiVersion(): string {
  const fromEnv = process.env.HEARTHKEY_UI_VERSION?.trim()
  if (fromEnv) return fromEnv.replace(/^v/, '')
  try {
    const described = execSync('git describe --tags --always --dirty', {
      stdio: ['ignore', 'pipe', 'ignore'],
    })
      .toString()
      .trim()
    return described ? `dev-${described.replace(/^v/, '')}` : 'dev'
  } catch {
    return 'dev'
  }
}

/** Writes dist/VERSION at the end of every build; the server reads it for its status. */
function versionFile(): Plugin {
  let outDir = 'dist'
  return {
    name: 'hearthkey-version-file',
    apply: 'build',
    configResolved(config) {
      outDir = config.build.outDir
    },
    closeBundle() {
      mkdirSync(outDir, { recursive: true })
      writeFileSync(join(outDir, 'VERSION'), uiVersion() + '\n')
    },
  }
}

export default defineConfig({
  plugins: [
    // Must run before the React plugin: generates src/routeTree.gen.ts from src/routes.
    tanstackRouter({
      target: 'react',
      autoCodeSplitting: true,
      // Route tests sit beside the routes they cover.
      routeFileIgnorePattern: '\\.test\\.tsx?$',
    }),
    // Compiles messages/*.json into src/paraglide/, which is committed like
    // routeTree.gen.ts so a build or a test never needs a generate step.
    // outputStructure is pinned because the plugin otherwise emits
    // locale-modules in dev and message-modules in build, which would make the
    // committed output depend on which command ran last.
    paraglideVitePlugin({
      project: './project.inlang',
      outdir: './src/paraglide',
      outputStructure: 'message-modules',
      emitTsDeclarations: true,
      strategy: ['localStorage', 'preferredLanguage', 'baseLocale'],
      localStorageKey: 'hearthkey.locale',
      emitPrettierIgnore: false,
      emitGitIgnore: false,
      emitReadme: false,
    }),
    react(),
    tailwindcss(),
    versionFile(),
  ],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 5173,
    // The browser must see the UI and the API as one origin: the session
    // cookie is SameSite=Strict. Host is kept so the server's same-site
    // check sees the origin the browser used.
    proxy: {
      '/api': { target: BACKEND, changeOrigin: false },
      '/healthz': { target: BACKEND, changeOrigin: false },
      '/readyz': { target: BACKEND, changeOrigin: false },
    },
  },
  test: {
    // Unit tests run in node; route and component tests opt into jsdom with
    // a `// @vitest-environment jsdom` line and render against src/test/harness.
    environment: 'node',
    include: ['src/**/*.test.{ts,tsx}'],
    setupFiles: ['src/test/setup.ts'],
  },
})
