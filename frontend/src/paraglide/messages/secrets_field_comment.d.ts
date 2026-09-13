/**
* | output |
* | --- |
* | "Comment" |
*
* @param {Secrets_Field_CommentInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_field_comment: ((inputs?: Secrets_Field_CommentInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Field_CommentInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Field_CommentInputs = {};
