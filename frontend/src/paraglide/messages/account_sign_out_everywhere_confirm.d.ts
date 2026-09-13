/**
* | output |
* | --- |
* | "Sign out everywhere" |
*
* @param {Account_Sign_Out_Everywhere_ConfirmInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_sign_out_everywhere_confirm: ((inputs?: Account_Sign_Out_Everywhere_ConfirmInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_Sign_Out_Everywhere_ConfirmInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_Sign_Out_Everywhere_ConfirmInputs = {};
