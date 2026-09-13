/**
* | output |
* | --- |
* | "That is not a valid email address." |
*
* @param {Error_Email_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_email_invalid: ((inputs?: Error_Email_InvalidInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Email_InvalidInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Email_InvalidInputs = {};
