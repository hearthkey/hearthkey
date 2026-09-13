/**
* | output |
* | --- |
* | "Create account and sign in" |
*
* @param {Setup_SubmitInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_submit: ((inputs?: Setup_SubmitInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Setup_SubmitInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Setup_SubmitInputs = {};
