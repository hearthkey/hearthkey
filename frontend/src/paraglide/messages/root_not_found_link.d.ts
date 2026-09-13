/**
* | output |
* | --- |
* | "Go to secrets" |
*
* @param {Root_Not_Found_LinkInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const root_not_found_link: ((inputs?: Root_Not_Found_LinkInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Root_Not_Found_LinkInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Root_Not_Found_LinkInputs = {};
