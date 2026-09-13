/**
* | output |
* | --- |
* | "That version number is not valid." |
*
* @param {Error_Version_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_version_invalid: ((inputs?: Error_Version_InvalidInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Version_InvalidInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Version_InvalidInputs = {};
