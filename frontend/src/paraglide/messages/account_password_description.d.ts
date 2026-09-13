/**
* | output |
* | --- |
* | "Changing it signs out your other sessions; this one stays." |
*
* @param {Account_Password_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_password_description: ((inputs?: Account_Password_DescriptionInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_Password_DescriptionInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_Password_DescriptionInputs = {};
