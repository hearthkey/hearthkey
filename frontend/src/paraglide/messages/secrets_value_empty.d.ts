/**
* | output |
* | --- |
* | "(empty)" |
*
* @param {Secrets_Value_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_value_empty: ((inputs?: Secrets_Value_EmptyInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Value_EmptyInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Value_EmptyInputs = {};
