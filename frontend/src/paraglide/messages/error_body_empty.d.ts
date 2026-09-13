/**
* | output |
* | --- |
* | "The request carried nothing." |
*
* @param {Error_Body_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_body_empty: ((inputs?: Error_Body_EmptyInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Body_EmptyInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Body_EmptyInputs = {};
