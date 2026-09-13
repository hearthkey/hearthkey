/**
* | output |
* | --- |
* | "Copied" |
*
* @param {Common_CopiedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_copied: ((inputs?: Common_CopiedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Common_CopiedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Common_CopiedInputs = {};
