// Compiler options for Paraglide, read by both the Vite plugin and the
// `paraglide-js compile` CLI so the two never drift. The output under
// src/paraglide is generated on install (`prepare`) and before every
// typecheck and build, and is not committed. (inlang regenerates
// project.inlang/.gitignore to ignore everything but settings.json, so this
// file was added with `git add -f`; tracked files stay tracked.)
//
// locale-modules: one module per locale instead of one per message. With two
// locales that is a handful of files; the cost is that a message nothing
// calls is not tree-shaken out of the bundle.
import { defineConfig } from '@inlang/paraglide-js';

export default defineConfig({
  outdir: './src/paraglide',
  outputStructure: 'locale-modules',
  emitTsDeclarations: true,
  strategy: ['localStorage', 'preferredLanguage', 'baseLocale'],
  localStorageKey: 'hearthkey.locale',
  // The output directory is ignored from the repository root.
  emitGitIgnore: false,
  emitPrettierIgnore: false,
  emitReadme: false,
});
