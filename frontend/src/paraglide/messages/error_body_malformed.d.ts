/**
* | output |
* | --- |
* | "The server could not read that request." |
*
* @param {Error_Body_MalformedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_body_malformed: ((inputs?: Error_Body_MalformedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Body_MalformedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Body_MalformedInputs = {};
