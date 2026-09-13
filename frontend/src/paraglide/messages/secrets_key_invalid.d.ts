/**
* | output |
* | --- |
* | "Letters, digits, _ . and -, with / between segments." |
*
* @param {Secrets_Key_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_key_invalid: ((inputs?: Secrets_Key_InvalidInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Key_InvalidInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Key_InvalidInputs = {};
