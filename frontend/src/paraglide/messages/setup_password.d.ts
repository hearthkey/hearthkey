/**
* | output |
* | --- |
* | "Password" |
*
* @param {Setup_PasswordInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_password: ((inputs?: Setup_PasswordInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Setup_PasswordInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Setup_PasswordInputs = {};
