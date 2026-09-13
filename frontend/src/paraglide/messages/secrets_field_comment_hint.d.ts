/**
* | output |
* | --- |
* | "optional" |
*
* @param {Secrets_Field_Comment_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_field_comment_hint: ((inputs?: Secrets_Field_Comment_HintInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Field_Comment_HintInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Field_Comment_HintInputs = {};
