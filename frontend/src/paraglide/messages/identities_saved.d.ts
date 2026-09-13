/**
* | output |
* | --- |
* | "Saved" |
*
* @param {Identities_SavedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_saved: ((inputs?: Identities_SavedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_SavedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_SavedInputs = {};
