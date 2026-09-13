/**
* | output |
* | --- |
* | "Change password" |
*
* @param {Account_Password_SubmitInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_password_submit: ((inputs?: Account_Password_SubmitInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_Password_SubmitInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_Password_SubmitInputs = {};
