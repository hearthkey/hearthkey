/**
* | output |
* | --- |
* | "The server could not read that request." |
*
* @param {Error_Body_Not_Single_ObjectInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_body_not_single_object: ((inputs?: Error_Body_Not_Single_ObjectInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Body_Not_Single_ObjectInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Body_Not_Single_ObjectInputs = {};
