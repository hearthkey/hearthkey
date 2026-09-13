/**
* | output |
* | --- |
* | "Value" |
*
* @param {Secrets_Field_ValueInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_field_value: ((inputs?: Secrets_Field_ValueInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Field_ValueInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Field_ValueInputs = {};
