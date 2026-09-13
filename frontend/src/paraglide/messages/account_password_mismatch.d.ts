/**
* | output |
* | --- |
* | "The passwords do not match." |
*
* @param {Account_Password_MismatchInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_password_mismatch: ((inputs?: Account_Password_MismatchInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_Password_MismatchInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_Password_MismatchInputs = {};
