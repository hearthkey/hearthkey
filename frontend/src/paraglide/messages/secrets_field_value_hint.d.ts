/**
* | output |
* | --- |
* | "leave untouched to keep the current value" |
*
* @param {Secrets_Field_Value_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_field_value_hint: ((inputs?: Secrets_Field_Value_HintInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Field_Value_HintInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Field_Value_HintInputs = {};
