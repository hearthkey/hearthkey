/**
* | output |
* | --- |
* | "This request was already decided elsewhere." |
*
* @param {Error_Already_DecidedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_already_decided: ((inputs?: Error_Already_DecidedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Already_DecidedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Already_DecidedInputs = {};
