/**
* | output |
* | --- |
* | "Delete" |
*
* @param {Common_DeleteInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_delete: ((inputs?: Common_DeleteInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Common_DeleteInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Common_DeleteInputs = {};
