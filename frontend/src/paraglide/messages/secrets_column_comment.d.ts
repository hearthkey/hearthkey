/**
* | output |
* | --- |
* | "Comment" |
*
* @param {Secrets_Column_CommentInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_column_comment: ((inputs?: Secrets_Column_CommentInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Column_CommentInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Column_CommentInputs = {};
