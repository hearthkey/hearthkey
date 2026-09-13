/**
* | output |
* | --- |
* | "Something went wrong on the server." |
*
* @param {Error_Internal_ErrorInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_internal_error: ((inputs?: Error_Internal_ErrorInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Internal_ErrorInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Internal_ErrorInputs = {};
