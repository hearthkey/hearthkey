/**
* | output |
* | --- |
* | "An identity with that name already exists." |
*
* @param {Error_Identity_Name_TakenInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_name_taken: ((inputs?: Error_Identity_Name_TakenInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Identity_Name_TakenInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Identity_Name_TakenInputs = {};
