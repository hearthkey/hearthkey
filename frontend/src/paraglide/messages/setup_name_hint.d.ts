/**
* | output |
* | --- |
* | "optional" |
*
* @param {Setup_Name_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_name_hint: ((inputs?: Setup_Name_HintInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Setup_Name_HintInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Setup_Name_HintInputs = {};
