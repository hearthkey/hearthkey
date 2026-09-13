/**
* | output |
* | --- |
* | "Nothing here." |
*
* @param {Root_Not_FoundInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const root_not_found: ((inputs?: Root_Not_FoundInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Root_Not_FoundInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Root_Not_FoundInputs = {};
