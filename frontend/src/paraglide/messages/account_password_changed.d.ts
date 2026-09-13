/**
* | output |
* | --- |
* | "Password changed. Your other sessions have been signed out." |
*
* @param {Account_Password_ChangedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_password_changed: ((inputs?: Account_Password_ChangedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_Password_ChangedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_Password_ChangedInputs = {};
