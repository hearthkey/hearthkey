/**
* | output |
* | --- |
* | "Machine identities may not write secrets." |
*
* @param {Error_Identity_Cannot_WriteInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_cannot_write: ((inputs?: Error_Identity_Cannot_WriteInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Identity_Cannot_WriteInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Identity_Cannot_WriteInputs = {};
