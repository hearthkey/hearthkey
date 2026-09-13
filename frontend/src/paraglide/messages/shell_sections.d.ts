/**
* | output |
* | --- |
* | "Sections" |
*
* @param {Shell_SectionsInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_sections: ((inputs?: Shell_SectionsInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Shell_SectionsInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Shell_SectionsInputs = {};
