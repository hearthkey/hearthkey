/**
* | output |
* | --- |
* | "Confirm password" |
*
* @param {Setup_ConfirmInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_confirm: ((inputs?: Setup_ConfirmInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Setup_ConfirmInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Setup_ConfirmInputs = {};
