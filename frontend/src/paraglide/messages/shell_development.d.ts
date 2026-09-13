/**
* | output |
* | --- |
* | "Development" |
*
* @param {Shell_DevelopmentInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_development: ((inputs?: Shell_DevelopmentInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Shell_DevelopmentInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Shell_DevelopmentInputs = {};
