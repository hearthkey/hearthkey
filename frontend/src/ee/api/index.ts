/**
 * The enterprise routes' client: one file per area, as `@/lib/api` has it,
 * with every shape in `types.ts`. Only `src/ee` imports this.
 */
export * from './types';
export * from './license';
export * from './organizations';
export * from './people';
export * from './policy';
