/**
* | output |
* | --- |
* | "{pattern} is not a valid pattern. Use letters, digits, _ . - and *, with / between segments." |
*
* @param {Identities_Pattern_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_pattern_invalid: ((inputs: Identities_Pattern_InvalidInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Pattern_InvalidInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Pattern_InvalidInputs = {
    pattern: NonNullable<unknown>;
};
