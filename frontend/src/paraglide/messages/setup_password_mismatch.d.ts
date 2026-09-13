/**
* | output |
* | --- |
* | "The passwords do not match." |
*
* @param {Setup_Password_MismatchInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_password_mismatch: ((inputs?: Setup_Password_MismatchInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Setup_Password_MismatchInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Setup_Password_MismatchInputs = {};
