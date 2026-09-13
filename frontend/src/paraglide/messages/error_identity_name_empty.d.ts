/**
* | output |
* | --- |
* | "A name is required." |
*
* @param {Error_Identity_Name_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_name_empty: ((inputs?: Error_Identity_Name_EmptyInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Identity_Name_EmptyInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Identity_Name_EmptyInputs = {};
