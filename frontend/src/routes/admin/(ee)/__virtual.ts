/**
 * The one place the open code registers the enterprise pages: their route
 * files live under `src/ee/routes` and are mounted here, at `/admin`, by the
 * router plugin. They are registered in every build; the licence, not the
 * build, decides what they may do, and the licence page is how a key is
 * entered in the first place. `(ee)` is a route group, so it adds nothing
 * to the address.
 */
export default [{ type: 'physical', pathPrefix: '', directory: '../../../ee/routes' }];
