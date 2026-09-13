/**
* | output |
* | --- |
* | "That address is not valid." |
*
* @param {Error_Path_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_path_invalid: ((inputs?: Error_Path_InvalidInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Path_InvalidInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Path_InvalidInputs = {};
