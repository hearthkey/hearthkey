/**
* | output |
* | --- |
* | "The server could not be reached." |
*
* @param {Error_UnreachableInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_unreachable: ((inputs?: Error_UnreachableInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_UnreachableInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_UnreachableInputs = {};
