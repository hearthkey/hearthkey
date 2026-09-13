/**
* | output |
* | --- |
* | "That identity no longer exists." |
*
* @param {Error_Identity_Not_FoundInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_not_found: ((inputs?: Error_Identity_Not_FoundInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Identity_Not_FoundInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Identity_Not_FoundInputs = {};
