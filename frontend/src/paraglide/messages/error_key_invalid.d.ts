/**
* | output |
* | --- |
* | "A key holds letters, digits, _ . and -, with / between segments; each segment starts with a letter, digit or _." |
*
* @param {Error_Key_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_key_invalid: ((inputs?: Error_Key_InvalidInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Key_InvalidInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Key_InvalidInputs = {};
