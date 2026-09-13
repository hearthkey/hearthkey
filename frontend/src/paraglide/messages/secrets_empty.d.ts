/**
* | output |
* | --- |
* | "No secrets yet." |
*
* @param {Secrets_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_empty: ((inputs?: Secrets_EmptyInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_EmptyInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_EmptyInputs = {};
