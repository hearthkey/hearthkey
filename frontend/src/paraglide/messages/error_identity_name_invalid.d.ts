/**
* | output |
* | --- |
* | "A name must be printable text." |
*
* @param {Error_Identity_Name_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_name_invalid: ((inputs?: Error_Identity_Name_InvalidInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Identity_Name_InvalidInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Identity_Name_InvalidInputs = {};
