/**
* | output |
* | --- |
* | "That action is not allowed here." |
*
* @param {Error_Method_Not_AllowedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_method_not_allowed: ((inputs?: Error_Method_Not_AllowedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Method_Not_AllowedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Method_Not_AllowedInputs = {};
