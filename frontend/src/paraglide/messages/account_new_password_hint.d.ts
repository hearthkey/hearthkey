/**
* | output |
* | --- |
* | "at least 8 characters" |
*
* @param {Account_New_Password_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_new_password_hint: ((inputs?: Account_New_Password_HintInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_New_Password_HintInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_New_Password_HintInputs = {};
