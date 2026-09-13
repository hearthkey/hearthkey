/**
* | output |
* | --- |
* | "May read" |
*
* @param {Identities_Field_PatternsInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_field_patterns: ((inputs?: Identities_Field_PatternsInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Field_PatternsInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Field_PatternsInputs = {};
