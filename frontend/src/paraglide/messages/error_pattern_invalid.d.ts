/**
* | output |
* | --- |
* | "{pattern} is not a valid pattern. Use letters, digits, _ . - and *, with / between segments." |
*
* @param {Error_Pattern_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_pattern_invalid: ((inputs: Error_Pattern_InvalidInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Pattern_InvalidInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Pattern_InvalidInputs = {
    pattern: NonNullable<unknown>;
};
