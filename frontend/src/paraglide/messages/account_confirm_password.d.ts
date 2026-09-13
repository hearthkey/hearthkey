/**
* | output |
* | --- |
* | "Confirm new password" |
*
* @param {Account_Confirm_PasswordInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_confirm_password: ((inputs?: Account_Confirm_PasswordInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_Confirm_PasswordInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_Confirm_PasswordInputs = {};
