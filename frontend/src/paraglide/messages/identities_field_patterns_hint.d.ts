/**
* | output |
* | --- |
* | "one pattern per line" |
*
* @param {Identities_Field_Patterns_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_field_patterns_hint: ((inputs?: Identities_Field_Patterns_HintInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Field_Patterns_HintInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Field_Patterns_HintInputs = {};
